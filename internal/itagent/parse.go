package itagent

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Everything here is pure text or value handling, so the rules for every operating system
// are tested on every operating system.

// parseUptime subtracts the age of process 1. On a host that is about zero; in a container
// /proc/uptime shows the host, and process 1 is when the container started.
func parseUptime(uptime, initStat string) *int64 {
	fields := strings.Fields(uptime)
	if len(fields) == 0 {
		return nil
	}
	total, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return nil
	}
	// The process name may contain spaces and brackets: count from the last bracket.
	if at := strings.LastIndexByte(initStat, ')'); at >= 0 {
		if rest := strings.Fields(initStat[at+1:]); len(rest) > 19 {
			if ticks, err := strconv.ParseFloat(rest[19], 64); err == nil && ticks/100 < total {
				total -= ticks / 100 // USER_HZ is 100 on every Linux Go supports
			}
		}
	}
	seconds := int64(total)
	return &seconds
}

type cpuTicks struct{ idle, total uint64 }

func (a cpuTicks) busySince(b cpuTicks) *float64 {
	if a.total <= b.total || a.idle < b.idle {
		return nil
	}
	v := 100 * (1 - float64(a.idle-b.idle)/float64(a.total-b.total))
	return &v
}

func parseProcStat(text string) (cpuTicks, bool) {
	line, _, _ := strings.Cut(text, "\n")
	fields := strings.Fields(line)
	if len(fields) < 5 || fields[0] != "cpu" {
		return cpuTicks{}, false
	}
	var t cpuTicks
	for i, raw := range fields[1:min(len(fields), 9)] { // guest time is already part of user time
		v, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			return cpuTicks{}, false
		}
		t.total += v
		if i == 3 || i == 4 { // idle and waiting for disk
			t.idle += v
		}
	}
	return t, true
}

func parseMeminfo(text string) *float64 {
	kb := map[string]float64{}
	for line := range strings.Lines(text) {
		name, rest, ok := strings.Cut(line, ":")
		if fields := strings.Fields(rest); ok && len(fields) > 0 {
			if v, err := strconv.ParseFloat(fields[0], 64); err == nil {
				kb[name] = v
			}
		}
	}
	available, ok := kb["MemAvailable"]
	if !ok { // kernels before 3.14
		available = kb["MemFree"] + kb["Buffers"] + kb["Cached"]
	}
	if kb["MemTotal"] <= 0 {
		return nil
	}
	v := 100 * (1 - available/kb["MemTotal"])
	return &v
}

type mount struct{ point, kind, name string }

// Only file systems on this server's own disks. Network mounts can hang, and snap, overlay
// and loop mounts say nothing about free space.
var localFileSystems = []string{"ext2", "ext3", "ext4", "xfs", "btrfs", "zfs", "f2fs", "jfs", "reiserfs", "bcachefs", "ntfs", "ntfs3", "vfat", "exfat"}

func parseMountinfo(text string) []mount {
	var mounts []mount
	seen := map[string]bool{}
	for line := range strings.Lines(text) {
		left, right, ok := strings.Cut(line, " - ")
		a, b := strings.Fields(left), strings.Fields(right)
		if !ok || len(a) < 6 || len(b) < 2 || !slices.Contains(localFileSystems, b[0]) || strings.HasPrefix(b[1], "/dev/loop") {
			continue
		}
		source := unescapeMount(b[1])
		// Bind mounts and btrfs subvolumes repeat the same disk.
		if seen[source] {
			continue
		}
		seen[source] = true
		name := strings.TrimPrefix(strings.TrimPrefix(source, "/dev/"), "mapper/")
		mounts = append(mounts, mount{point: unescapeMount(a[4]), kind: b[0], name: name})
	}
	return mounts
}

func unescapeMount(s string) string {
	return strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`).Replace(s)
}

// parseSystemd reads blocks from "systemctl show". It returns services that should be up,
// plus any that failed. Disabled, masked and finished one-time units are not a problem.
func parseSystemd(text string) []service {
	var out []service
	for block := range strings.SplitSeq(strings.ReplaceAll(text, "\r\n", "\n"), "\n\n") {
		p := map[string]string{}
		for line := range strings.Lines(block) {
			if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
				p[k] = v
			}
		}
		name := strings.TrimSuffix(p["Id"], ".service")
		if name == "" || p["LoadState"] == "masked" || p["LoadState"] == "not-found" {
			continue
		}
		state := ""
		switch active := p["ActiveState"]; {
		case active == "failed": // includes start-limit-hit
			state = failed
		case p["Type"] == "oneshot":
			continue
		case active == "active" && p["SubState"] == "running":
			state = running
		case active == "active": // started fine and finished
			continue
		case active == "activating" || active == "deactivating" || active == "reloading" || active == "maintenance":
			state = waiting
		case p["TriggeredBy"] != "" && active == "inactive":
			state = waiting
		case active == "inactive" && p["ConditionResult"] == "no" && p["ConditionTimestampMonotonic"] != "0":
			continue // systemd decided it does not apply to this server
		case active == "inactive" && strings.HasPrefix(p["UnitFileState"], "enabled"):
			state = stopped
		default:
			continue
		}
		out = append(out, service{name, state})
	}
	return out
}

func parseOpenRC(text string) []service {
	states := map[string]string{"started": running, "stopped": stopped, "crashed": failed, "starting": waiting,
		"stopping": waiting, "inactive": waiting, "scheduled": waiting}
	var out []service
	for line := range strings.Lines(text) {
		name, state, ok := strings.Cut(line, "=")
		if ok {
			if known := states[strings.TrimSpace(state)]; known != "" {
				out = append(out, service{strings.TrimSpace(name), known})
			}
		}
	}
	return out
}

// sysvState judges a SysV service from its PID file alone. Asking the init script would
// mean running it.
func sysvState(pidFile bool, alive bool) string {
	switch {
	case alive:
		return running
	case pidFile:
		return failed
	}
	return "unknown"
}

// parseLaunchctl reads "launchctl list" for the system domain, which holds LaunchDaemons only.
// A job without a process is normal on macOS: it starts when it is needed.
func parseLaunchctl(text string) []service {
	var out []service
	for line := range strings.Lines(text) {
		f := strings.Fields(line)
		if len(f) != 3 || f[0] == "PID" || strings.HasPrefix(f[2], "com.apple.") || strings.HasPrefix(f[2], "0x") {
			continue
		}
		state := failed
		if f[0] != "-" {
			state = running
		} else if f[1] == "0" || f[1] == "-9" || f[1] == "-15" { // finished, or ended by macOS when idle
			state = waiting
		}
		out = append(out, service{f[2], state})
	}
	return out
}

var topIdle = regexp.MustCompile(`CPU usage:.*?([0-9.]+)% idle`)

func parseTop(text string) *float64 {
	all := topIdle.FindAllStringSubmatch(text, -1)
	if len(all) < 2 { // the first sample covers the time since boot
		return nil
	}
	idle, err := strconv.ParseFloat(all[len(all)-1][1], 64)
	if err != nil {
		return nil
	}
	v := 100 - idle
	return &v
}

func parseVMStat(text string, total uint64) *float64 {
	pageSize, free := 0.0, 0.0
	for line := range strings.Lines(text) {
		if _, rest, ok := strings.Cut(line, "page size of "); ok {
			pageSize, _ = strconv.ParseFloat(strings.Fields(rest)[0], 64)
			continue
		}
		name, value, _ := strings.Cut(line, ":")
		switch name {
		case "Pages free", "Pages inactive", "Pages speculative":
			v, err := strconv.ParseFloat(strings.Trim(strings.TrimSpace(value), "."), 64)
			if err != nil {
				return nil
			}
			free += v
		}
	}
	if pageSize == 0 || total == 0 || free == 0 {
		return nil
	}
	v := 100 * (1 - free*pageSize/float64(total))
	return &v
}

var apfsVolume = regexp.MustCompile(`^/dev/(disk[0-9]+)`)

type macMount struct {
	source, point, kind string
	readOnly            bool
	total, used         int64
	freeInodes          int64
}

// macDisks reports each APFS container once, because its volumes share the same free space.
func macDisks(mounts []macMount) []disk {
	var out []disk
	seen := map[string]bool{}
	for _, m := range mounts {
		match := apfsVolume.FindStringSubmatch(m.source)
		hidden := strings.HasPrefix(m.point, "/System/Volumes/") && m.point != "/System/Volumes/Data"
		if match == nil || hidden || m.readOnly && m.point != "/" || (m.kind != "apfs" && m.kind != "hfs") {
			continue
		}
		name := match[1]
		if m.kind == "hfs" {
			name = strings.TrimPrefix(m.source, "/dev/")
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		d := disk{Name: name, Total: m.total, Used: m.used}
		if m.kind == "hfs" {
			d.FreeInodes = &m.freeInodes
		}
		out = append(out, d)
	}
	return out
}

// winService holds the raw Windows values that decide a state.
type winService struct {
	name              string
	kind, state       uint32
	exitCode          uint32
	start             uint32
	delayed, triggers bool
}

// Windows constants, repeated here so the rules can be tested elsewhere.
const (
	winUserService  = 0x40
	winStopped      = 1
	winRunning      = 4
	winAutoStart    = 2
	winDisabled     = 4
	winNeverStarted = 1077
)

func (w winService) classify(uptime int64) (service, bool) {
	if w.kind&winUserService != 0 { // one copy per signed-in user, with a changing name
		return service{}, false
	}
	state := waiting // starting, stopping, paused
	switch w.state {
	case winRunning:
		state = running
	case winStopped:
		switch {
		case w.start == winDisabled:
			return service{}, false
		case w.start != winAutoStart: // manual, also the passive node of a cluster
			return service{}, false
		case w.exitCode != 0 && w.exitCode != winNeverStarted: // for example 1069, wrong service password
			state = failed
		case w.triggers || w.delayed && uptime < 600:
			state = waiting
		default:
			state = stopped
		}
	}
	return service{w.name, state}, true
}
