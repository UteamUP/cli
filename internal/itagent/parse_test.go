package itagent

import (
	"context"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

func near(v *float64, want float64) bool { return v != nil && *v > want-0.01 && *v < want+0.01 }

func wantServices(t *testing.T, got []service, want string) {
	t.Helper()
	parts := make([]string, 0, len(got))
	for _, s := range got {
		parts = append(parts, s.Name+"="+s.State)
	}
	if joined := strings.Join(parts, " "); joined != want {
		t.Errorf("got  %s\nwant %s", joined, want)
	}
}

func TestLinuxNumbers(t *testing.T) {
	stat := func(start string) string {
		return "1 (my (odd) init) S 0 1 1 0 -1 4194560 1 1 1 1 1 1 1 1 20 0 1 0 " + start + " 1 1"
	}
	if v := parseUptime("100000.50 5.0", stat("3")); v == nil || *v != 100000 {
		t.Errorf("host uptime %v", v)
	}
	if v := parseUptime("100000.50 5.0", stat("9900000")); v == nil || *v != 1000 {
		t.Errorf("container uptime %v", v)
	}
	if parseUptime("", "") != nil {
		t.Error("made up an uptime")
	}
	a, ok := parseProcStat("cpu  100 0 100 700 100 0 0 0 50 0\ncpu0 1")
	b, ok2 := parseProcStat("cpu  150 0 150 1400 100 0 0 200 90 0\n")
	if !ok || !ok2 || !near(b.busySince(a), 30) {
		t.Errorf("cpu %v", b.busySince(a))
	}
	if a.busySince(b) != nil {
		t.Error("a counter that went back gave a number")
	}
	if v := parseMeminfo("MemTotal: 1000 kB\nMemFree: 100 kB\nMemAvailable: 750 kB\nCached: 600 kB\n"); !near(v, 25) {
		t.Errorf("memory %v", v)
	}
	if v := parseMeminfo("MemTotal: 1000 kB\nMemFree: 100 kB\nBuffers: 100 kB\nCached: 300 kB\n"); !near(v, 50) {
		t.Errorf("old kernel memory %v", v)
	}
	if parseMeminfo("") != nil {
		t.Error("made up memory")
	}
}

func TestLinuxMountsSkipWhatCanHangOrMislead(t *testing.T) {
	text := `22 1 8:1 / / rw shared:1 - ext4 /dev/sda1 rw
23 1 0:20 / /proc rw - proc proc rw
24 1 7:1 / /snap/core/1 ro - squashfs /dev/loop1 ro
25 1 0:40 / /mnt/nfs rw - nfs4 server:/x rw
26 1 0:41 / /var/lib/docker/overlay2/x rw - overlay overlay rw
27 1 8:1 /srv /srv rw - ext4 /dev/sda1 rw
28 1 253:0 / /data\040disk rw - xfs /dev/mapper/vg-data rw
29 1 0:50 /@home /home rw - btrfs /dev/sdb1 rw
30 1 0:51 /@var /var rw - btrfs /dev/sdb1 rw
31 1 7:2 / /mnt/image rw - ext4 /dev/loop2 rw
`
	var got []string
	for _, m := range parseMountinfo(text) {
		got = append(got, m.name+"@"+m.point)
	}
	if want := []string{"sda1@/", "vg-data@/data disk", "sdb1@/home"}; !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestLinuxServices(t *testing.T) {
	unit := func(name, load, active, sub, kind, file, extra string) string {
		return "Id=" + name + ".service\nLoadState=" + load + "\nActiveState=" + active + "\nSubState=" + sub + "\nType=" + kind + "\nUnitFileState=" + file + "\n" + extra
	}
	text := strings.Join([]string{
		unit("nginx", "loaded", "active", "running", "forking", "enabled", ""),
		unit("db", "loaded", "failed", "failed", "simple", "enabled", ""), // start-limit-hit ends here too
		unit("backup", "loaded", "inactive", "dead", "oneshot", "static", "TriggeredBy=backup.timer\n"),
		unit("job", "loaded", "failed", "failed", "oneshot", "static", ""),
		unit("firewall", "loaded", "active", "exited", "simple", "enabled", ""),
		unit("slow", "loaded", "activating", "auto-restart", "simple", "enabled", ""),
		unit("off", "loaded", "inactive", "dead", "simple", "disabled", ""),
		unit("gone", "masked", "inactive", "dead", "simple", "masked", ""),
		unit("web", "loaded", "inactive", "dead", "simple", "enabled", "ConditionResult=yes\nConditionTimestampMonotonic=5\n"),
		unit("vmtools", "loaded", "inactive", "dead", "simple", "enabled", "ConditionResult=no\nConditionTimestampMonotonic=5\n"),
		unit("docker", "loaded", "inactive", "dead", "notify", "disabled", "TriggeredBy=docker.socket\n"),
	}, "\n")
	wantServices(t, parseSystemd(text), "nginx=running db=failed job=failed slow=waiting web=stopped docker=waiting")
	wantServices(t, parseOpenRC("[default]\nsshd = started\ncron = crashed\nntpd = stopped\nacpid = starting\n"),
		"sshd=running cron=failed ntpd=stopped acpid=waiting")
	if sysvState(true, true) != running || sysvState(true, false) != failed || sysvState(false, false) != "unknown" {
		t.Error("SysV guessed a state")
	}
}

func TestMacRules(t *testing.T) {
	wantServices(t, parseLaunchctl("PID\tStatus\tLabel\n10\t0\tcom.apple.x\n55\t-9\tcom.acme.on\n-\t0\tcom.acme.demand\n-\t-15\tcom.acme.idle\n-\t78\tcom.acme.bad\n"),
		"com.acme.on=running com.acme.demand=waiting com.acme.idle=waiting com.acme.bad=failed")
	disks := macDisks([]macMount{
		{source: "/dev/disk3s1s1", point: "/", kind: "apfs", readOnly: true, total: 100, used: 60},
		{source: "/dev/disk3s5", point: "/System/Volumes/Data", kind: "apfs", total: 100, used: 60},
		{source: "/dev/disk1s1", point: "/System/Volumes/iSCPreboot", kind: "apfs", total: 5, used: 1},
		{source: "/dev/disk9s1", point: "/Volumes/Installer", kind: "hfs", readOnly: true, total: 5, used: 5},
		{source: "/dev/disk5s2", point: "/Volumes/Old", kind: "hfs", total: 50, used: 10, freeInodes: 3},
		{source: "server:/x", point: "/Volumes/x", kind: "nfs", total: 5, used: 5},
	})
	if len(disks) != 2 || disks[0].Name != "disk3" || disks[0].FreeInodes != nil || disks[1].Name != "disk5s2" {
		t.Errorf("disks %+v", disks)
	}
	if v := parseTop("CPU usage: 90.0% user, 5.0% sys, 5.0% idle\nCPU usage: 5.0% user, 5.0% sys, 90.0% idle\n"); !near(v, 10) {
		t.Errorf("cpu %v", v)
	}
	if parseTop("CPU usage: 90.0% user, 5.0% sys, 5.0% idle\n") != nil {
		t.Error("the average since boot was used")
	}
	if v := parseVMStat("Mach Virtual Memory Statistics: (page size of 100 bytes)\nPages free: 10.\nPages active: 50.\nPages inactive: 20.\nPages speculative: 10.\n", 10000); !near(v, 60) {
		t.Errorf("memory %v", v)
	}
}

func TestWindowsServices(t *testing.T) {
	auto := winService{name: "W3SVC", kind: 0x20, state: winStopped, start: winAutoStart}
	with := func(change func(*winService)) winService { w := auto; change(&w); return w }
	for name, c := range map[string]struct {
		in     winService
		uptime int64
		want   string
	}{
		"running":            {with(func(w *winService) { w.state = winRunning }), 9999, running},
		"stopped":            {auto, 9999, stopped},
		"wrong password":     {with(func(w *winService) { w.exitCode = 1069 }), 9999, failed},
		"never started":      {with(func(w *winService) { w.exitCode = winNeverStarted }), 9999, stopped},
		"delayed after boot": {with(func(w *winService) { w.delayed = true }), 60, waiting},
		"delayed long ago":   {with(func(w *winService) { w.delayed = true }), 9999, stopped},
		"starts on event":    {with(func(w *winService) { w.triggers = true }), 9999, waiting},
		"stuck starting":     {with(func(w *winService) { w.state = 2 }), 9999, waiting},
		"disabled":           {with(func(w *winService) { w.start = winDisabled }), 9999, ""},
		"manual or passive":  {with(func(w *winService) { w.start = 3 }), 9999, ""},
		"per user":           {with(func(w *winService) { w.kind, w.state = 0xD0, winRunning }), 9999, ""},
	} {
		if got, _ := c.in.classify(c.uptime); got.State != c.want {
			t.Errorf("%s: %q, want %q", name, got.State, c.want)
		}
	}
}

func TestReadingsFitTheContract(t *testing.T) {
	services := []service{{"dup", running}, {"dup", failed}, {"  ", running}, {"a/b\\c\x00", "odd"}}
	for i := range 200 {
		services = append(services, service{"ok-" + strings.Repeat("x", i), running})
	}
	services = append(services, service{"broken", failed})
	got := tidyServices(services)
	if len(got) != maxEntries || got[0].Name != "broken" || got[1] != (service{"a.b.c", "unknown"}) {
		t.Errorf("%d %+v", len(got), got[:3])
	}
	if n := len(utf16.Encode([]rune(label(strings.Repeat("😀", 80))))); n > maxLabel {
		t.Errorf("label has %d units", n)
	}
	disks := tidyDisks([]disk{{"ok", 10, 5, nil}, {"over", 10, 11, nil}, {"empty", 0, 0, nil}, {"ok", 10, 1, nil}})
	if len(disks) != 1 || disks[0].Used != 5 {
		t.Errorf("%+v", disks)
	}
	high := 100.4
	if v := percent(&high); *v != 100 {
		t.Errorf("percent %v", *v)
	}
}

func TestVersions(t *testing.T) {
	for v, ok := range map[string]bool{"6.7.0": true, "0.0.1": true, "6.7": false, "v6.7.0": false, "6.7.0-rc1": false, "06.7.0": false, "dev": false} {
		if ValidVersion(v) != ok {
			t.Errorf("%s", v)
		}
	}
	if !versionLess("6.9.9", "6.10.0") || versionLess("7.0.0", "6.10.0") || versionLess("1.0.0", "1.0.0") {
		t.Error("versions compare as text")
	}
}

// The real readers must work on whatever machine runs the tests, and stay silent when off.
func TestReadThisMachine(t *testing.T) {
	if s := collect(t.Context(), nil); s.Uptime != nil || s.CPU != nil || s.Memory != nil || s.Disks != nil || s.Services != nil || s.Reboot != nil {
		t.Fatalf("read without permission: %+v", s)
	}
	s := collect(t.Context(), readNames)
	if s.Uptime == nil || s.CPU == nil || s.Memory == nil {
		t.Errorf("missing basics: %+v", s)
	}
	t.Logf("uptime %v cpu %v memory %v disks %d services %d reboot %v", s.Uptime != nil, s.CPU != nil, s.Memory != nil, len(s.Disks), len(s.Services), s.Reboot != nil)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if collect(ctx, []string{"cpu"}).CPU != nil {
		t.Error("ignored a stop request")
	}
}
