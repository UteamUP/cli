package itagent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

func defaultPaths() (stateDir, program string, err error) {
	return "/var/lib/uteamup-agent", "/opt/uteamup-agent/uteamup-agent", nil
}

func machineID(context.Context) (string, error) {
	id := readText("/etc/machine-id")
	if id == "" {
		id = readText("/var/lib/dbus/machine-id")
	}
	// Changes when a virtual machine is copied, even if the copy keeps /etc/machine-id.
	hardware := readText("/sys/class/dmi/id/product_uuid")
	if id == "" && hardware == "" {
		return "", errors.New("no machine identity")
	}
	return machineHash(id, hardware), nil
}

func readText(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func readUptime(context.Context) *int64 {
	return parseUptime(readText("/proc/uptime"), readText("/proc/1/stat"))
}

func readCPU(ctx context.Context) *float64 {
	first, ok := parseProcStat(readText("/proc/stat"))
	if !ok || !wait(ctx, time.Second) {
		return nil
	}
	second, ok := parseProcStat(readText("/proc/stat"))
	if !ok {
		return nil
	}
	return second.busySince(first)
}

func wait(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

func readMemory(context.Context) *float64 { return parseMeminfo(readText("/proc/meminfo")) }

// stuck remembers disks whose driver has not answered yet, so they are never asked twice.
var stuck sync.Map

func readDisks(ctx context.Context) []disk {
	var out []disk
	for _, m := range parseMountinfo(readText("/proc/self/mountinfo")) {
		if _, busy := stuck.LoadOrStore(m.name, true); busy {
			continue
		}
		answer := make(chan *disk, 1)
		go func() {
			defer stuck.Delete(m.name)
			answer <- statDisk(m)
		}()
		select {
		case d := <-answer:
			if d != nil {
				out = append(out, *d)
			}
		case <-time.After(2 * time.Second):
		case <-ctx.Done():
			return out
		}
	}
	return out
}

func statDisk(m mount) *disk {
	var fs unix.Statfs_t
	if unix.Statfs(m.point, &fs) != nil || fs.Blocks == 0 || fs.Blocks < fs.Bfree {
		return nil
	}
	size := int64(fs.Frsize)
	if size <= 0 {
		size = int64(fs.Bsize)
	}
	used := int64(fs.Blocks-fs.Bfree) * size
	// Space reserved for root is left out, so the disk shows full when programs see it full.
	d := &disk{Name: m.name, Used: used, Total: used + int64(fs.Bavail)*size}
	if m.point == "/" {
		d.Name = "root"
	}
	if fs.Files > 0 {
		free := int64(fs.Ffree)
		d.FreeInodes = &free
	}
	return d
}

const (
	initSystemd = "systemd"
	initOpenRC  = "openrc"
	initSysV    = "sysv"
)

func initSystem() string {
	if info, err := os.Stat("/run/systemd/system"); err == nil && info.IsDir() {
		return initSystemd
	}
	if info, err := os.Stat("/run/openrc"); err == nil && info.IsDir() {
		return initOpenRC
	}
	if info, err := os.Stat("/etc/init.d"); err == nil && info.IsDir() && readText("/proc/1/comm") == "init" {
		return initSysV
	}
	return ""
}

func systemctl() string { return firstFile("/usr/bin/systemctl", "/bin/systemctl") }

func readServices(ctx context.Context) []service {
	switch initSystem() {
	case initSystemd:
		text, err := tool(ctx, systemctl(), "show", "*.service", "--no-pager",
			"--property=Id,LoadState,ActiveState,SubState,Type,UnitFileState,TriggeredBy,ConditionResult,ConditionTimestampMonotonic")
		if err == nil {
			return parseSystemd(text)
		}
	case initOpenRC:
		if text, err := tool(ctx, firstFile("/bin/rc-status", "/sbin/rc-status", "/usr/bin/rc-status"), "-f", "ini"); err == nil {
			return parseOpenRC(text)
		}
	case initSysV:
		return sysvServices("/")
	}
	return nil
}

var (
	defaultRunlevel = regexp.MustCompile(`(?m)^[^#:]*:([0-9]):initdefault:`)
	sysvStart       = regexp.MustCompile(`^S[0-9]{2}(.+)$`)
)

func sysvServices(root string) []service {
	level := "2"
	if m := defaultRunlevel.FindStringSubmatch(readText(filepath.Join(root, "etc/inittab"))); m != nil {
		level = m[1]
	}
	entries, err := os.ReadDir(filepath.Join(root, "etc/rc"+level+".d"))
	if err != nil {
		entries, _ = os.ReadDir(filepath.Join(root, "etc/rc.d/rc"+level+".d"))
	}
	var out []service
	for _, entry := range entries {
		m := sysvStart.FindStringSubmatch(entry.Name())
		if m == nil {
			continue
		}
		text := ""
		for _, dir := range []string{"run", "var/run"} {
			for _, name := range []string{m[1] + ".pid", m[1] + "/" + m[1] + ".pid"} {
				if text == "" {
					text = readText(filepath.Join(root, dir, name))
				}
			}
		}
		pid, err := strconv.Atoi(text)
		alive := false
		if err == nil && pid > 1 {
			_, statErr := os.Stat("/proc/" + strconv.Itoa(pid))
			alive = statErr == nil
		}
		out = append(out, service{m[1], sysvState(err == nil, alive)})
	}
	return out
}

func readReboot(context.Context) *bool { return linuxReboot("/") }

// linuxReboot answers only where the distribution keeps a marker. Otherwise it stays unknown.
func linuxReboot(root string) *bool {
	exists := func(path string) bool { _, err := os.Stat(filepath.Join(root, path)); return err == nil }
	pending := exists("run/reboot-required") || exists("var/run/reboot-required") || exists("run/reboot-needed")
	if !pending && !exists("usr/share/update-notifier/notify-reboot-required") && !exists("etc/kernel/postinst.d/unattended-upgrades") {
		return nil
	}
	return &pending
}

const (
	unitName = "uteamup-agent"
	unitPath = "/etc/systemd/system/uteamup-agent.service"
	rcPath   = "/etc/init.d/uteamup-agent"
)

// The sandbox leaves the agent able to read system state and write only its own directory.
const systemdUnit = `[Unit]
Description=UteamUP server agent
Documentation=https://uteamup.com
Wants=network-online.target
After=network-online.target
StartLimitIntervalSec=900
StartLimitBurst=10

[Service]
Type=simple
ExecStart=/opt/uteamup-agent/uteamup-agent it agent run
Restart=on-failure
RestartSec=30
StateDirectory=uteamup-agent
StateDirectoryMode=0700
UMask=0077
Nice=10
IOSchedulingClass=idle
CPUQuota=10%
MemoryMax=128M
TasksMax=64
OOMScoreAdjust=500
NoNewPrivileges=yes
CapabilityBoundingSet=CAP_DAC_READ_SEARCH
ProtectSystem=strict
ReadWritePaths=/opt/uteamup-agent
ProtectHome=read-only
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX
RestrictNamespaces=yes
RestrictSUIDSGID=yes
LockPersonality=yes
MemoryDenyWriteExecute=yes
SystemCallArchitectures=native

[Install]
WantedBy=multi-user.target
`

const openrcService = `#!/sbin/openrc-run
name="UteamUP server agent"
supervisor=supervise-daemon
command="/opt/uteamup-agent/uteamup-agent"
command_args="it agent run"
command_args_foreground="it agent run"
respawn_delay=30
respawn_max=3
respawn_period=600
umask=077
SSD_NICELEVEL=10

depend() {
	need net
	after firewall
}
`

type linuxServices struct{ kind string }

func newServiceManager() serviceManager { return linuxServices{initSystem()} }

func (l linuxServices) run(args ...string) error {
	path := systemctl()
	if l.kind == initOpenRC {
		path = firstFile("/sbin/rc-service", "/usr/sbin/rc-service", "/usr/bin/rc-service")
		if args[0] == "add" || args[0] == "del" {
			path = firstFile("/sbin/rc-update", "/usr/sbin/rc-update", "/usr/bin/rc-update")
		}
	}
	if path == "" {
		return errors.New("the service control program was not found")
	}
	_, err := tool(context.Background(), path, args...)
	return err
}

func (l linuxServices) supported() error {
	if l.kind == initSystemd || l.kind == initOpenRC {
		return nil
	}
	return errors.New("this server needs systemd or OpenRC to run the agent. Containers and SysV init are not supported")
}

func (l linuxServices) install(string) error {
	if l.kind == initOpenRC {
		if err := writeRootFile(rcPath, openrcService, 0o755); err != nil {
			return err
		}
		return l.run("add", unitName, "default")
	}
	if err := writeRootFile(unitPath, systemdUnit, 0o644); err != nil {
		return err
	}
	if err := l.run("daemon-reload"); err != nil {
		return err
	}
	return l.run("enable", unitName)
}

func (l linuxServices) start() error {
	if l.kind == initOpenRC {
		return l.run(unitName, "start")
	}
	_ = l.run("reset-failed", unitName)
	return l.run("start", unitName)
}

func (l linuxServices) stop() error {
	if l.state() != running {
		return nil
	}
	if l.kind == initOpenRC {
		return l.run(unitName, "stop")
	}
	return l.run("stop", unitName)
}

func (l linuxServices) uninstall() error {
	path := unitPath
	if l.kind == initOpenRC {
		path = rcPath
	}
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if l.kind == initOpenRC {
		if err := l.stop(); err != nil {
			return err
		}
		if err := l.run("del", unitName); err != nil {
			return err
		}
		return deleteFile(path)
	}
	if err := l.run("disable", "--now", unitName); err != nil {
		return err
	}
	if err := deleteFile(path); err != nil {
		return err
	}
	return l.run("daemon-reload")
}

func (l linuxServices) state() string {
	path := unitPath
	if l.kind == initOpenRC {
		path = rcPath
	}
	if _, err := os.Lstat(path); err != nil {
		return "not installed"
	}
	if l.kind == initOpenRC {
		if l.run(unitName, "status") == nil {
			return running
		}
		return stopped
	}
	text, err := tool(context.Background(), systemctl(), "show", unitName, "--property=ActiveState")
	switch {
	case err != nil:
		return "unknown"
	case strings.Contains(text, "=active"), strings.Contains(text, "=activating"), strings.Contains(text, "=deactivating"):
		return running // a unit waiting to restart must also be stopped before an update
	}
	return stopped
}
