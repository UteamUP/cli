package itagent

import (
	"context"
	"errors"
	"os"
	"regexp"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

const (
	launchLabel = "com.uteamup.agent"
	launchPath  = "/Library/LaunchDaemons/com.uteamup.agent.plist"
	launchctl   = "/bin/launchctl"
)

func defaultPaths() (stateDir, program string, err error) {
	return "/Library/Application Support/UteamUPAgent", "/Library/UteamUPAgent/uteamup-agent", nil
}

var platformUUID = regexp.MustCompile(`"IOPlatformUUID" = "([0-9A-F-]{36})"`)

func machineID(ctx context.Context) (string, error) {
	text, err := tool(ctx, "/usr/sbin/ioreg", "-rd1", "-c", "IOPlatformExpertDevice")
	if err != nil {
		return "", err
	}
	match := platformUUID.FindStringSubmatch(text)
	if match == nil {
		return "", errors.New("no machine identity")
	}
	return machineHash(match[1]), nil
}

// Time asleep counts as uptime: a sleeping Mac did not fail or restart.
func readUptime(context.Context) *int64 {
	boot, err := unix.SysctlTimeval("kern.boottime")
	if err != nil {
		return nil
	}
	seconds := time.Now().Unix() - boot.Sec
	return &seconds
}

func readCPU(ctx context.Context) *float64 {
	text, err := tool(ctx, "/usr/bin/top", "-l", "2", "-n", "0", "-s", "1")
	if err != nil {
		return nil
	}
	return parseTop(text)
}

func readMemory(ctx context.Context) *float64 {
	total, err := unix.SysctlUint64("hw.memsize")
	if err != nil {
		return nil
	}
	text, err := tool(ctx, "/usr/bin/vm_stat")
	if err != nil {
		return nil
	}
	return parseVMStat(text, total)
}

// Purgeable space counts as used, because macOS only frees it on request.
func readDisks(context.Context) []disk {
	n, err := unix.Getfsstat(nil, unix.MNT_NOWAIT) // cached values, so a dead mount cannot hang it
	if err != nil || n == 0 {
		return nil
	}
	list := make([]unix.Statfs_t, n)
	if n, err = unix.Getfsstat(list, unix.MNT_NOWAIT); err != nil {
		return nil
	}
	mounts := make([]macMount, 0, n)
	for _, fs := range list[:min(n, len(list))] {
		if fs.Flags&unix.MNT_LOCAL == 0 {
			continue
		}
		size := int64(fs.Bsize)
		mounts = append(mounts, macMount{
			source: unix.ByteSliceToString(fs.Mntfromname[:]), point: unix.ByteSliceToString(fs.Mntonname[:]),
			kind: unix.ByteSliceToString(fs.Fstypename[:]), readOnly: fs.Flags&unix.MNT_RDONLY != 0,
			total: int64(fs.Blocks) * size, used: int64(fs.Blocks-fs.Bavail) * size, freeInodes: int64(fs.Ffree),
		})
	}
	return macDisks(mounts)
}

func readServices(ctx context.Context) []service {
	if !isAdmin() {
		return nil // without root this would list the user's own LaunchAgents
	}
	text, err := tool(ctx, launchctl, "list")
	if err != nil {
		return nil
	}
	return parseLaunchctl(text)
}

// macOS has no supported way to ask, so the field stays unknown.
func readReboot(context.Context) *bool { return nil }

const launchDaemon = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>com.uteamup.agent</string>
	<key>ProgramArguments</key>
	<array>
		<string>/Library/UteamUPAgent/uteamup-agent</string>
		<string>it</string><string>agent</string><string>run</string>
	</array>
	<key>RunAtLoad</key><true/>
	<key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>
	<key>ThrottleInterval</key><integer>30</integer>
	<key>ProcessType</key><string>Background</string>
	<key>LowPriorityIO</key><true/>
	<key>Nice</key><integer>10</integer>
	<key>Umask</key><integer>63</integer>
</dict>
</plist>
`

type macServices struct{}

func newServiceManager() serviceManager { return macServices{} }

func (macServices) supported() error { return nil }

func (macServices) install(string) error { return writeRootFile(launchPath, launchDaemon, 0o644) }

func (macServices) start() error {
	_, err := tool(context.Background(), launchctl, "bootstrap", "system", launchPath)
	return err
}

func (m macServices) loaded() (string, bool) {
	text, err := tool(context.Background(), launchctl, "print", "system/"+launchLabel)
	return text, err == nil
}

func (m macServices) stop() error {
	if _, ok := m.loaded(); !ok {
		return nil
	}
	if _, err := tool(context.Background(), launchctl, "bootout", "system/"+launchLabel); err != nil {
		if _, ok := m.loaded(); ok {
			return err
		}
	}
	for range 50 { // bootout returns before the job is gone, and bootstrap then fails
		if _, ok := m.loaded(); !ok {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return errors.New("the service is still stopping")
}

func (m macServices) uninstall() error {
	if err := m.stop(); err != nil {
		return err
	}
	return deleteFile(launchPath)
}

func (m macServices) state() string {
	if _, err := os.Lstat(launchPath); err != nil {
		return "not installed"
	}
	text, ok := m.loaded()
	if ok && strings.Contains(text, "state = running") {
		return running
	}
	return stopped
}
