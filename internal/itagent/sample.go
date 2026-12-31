package itagent

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
)

const (
	maxEntries      = 128
	maxLabel        = 100
	collectDeadline = 20 * time.Second

	running = "running"
	stopped = "stopped"
	waiting = "waiting"
	failed  = "failed"
)

type disk struct {
	Name       string `json:"name"`
	Total      int64  `json:"totalBytes"`
	Used       int64  `json:"usedBytes"`
	FreeInodes *int64 `json:"freeInodes,omitempty"`
}

type service struct {
	Name  string `json:"name"`
	State string `json:"state"`
}

// sample is one reading. A nil field was not allowed or could not be read, never "healthy".
type sample struct {
	Sequence int64     `json:"sequence"`
	Version  string    `json:"version"`
	Uptime   *int64    `json:"uptimeSeconds,omitempty"`
	CPU      *float64  `json:"cpuPercent,omitempty"`
	Memory   *float64  `json:"memoryPercent,omitempty"`
	Reboot   *bool     `json:"rebootPending,omitempty"`
	Disks    []disk    `json:"disks,omitempty"`
	Services []service `json:"services,omitempty"`
	// Proof is added while sending, so a waiting reading never carries an old fingerprint.
	Proof *Proof `json:"proof,omitempty"`
}

// allowed drops every field outside the current permission. It runs again right before
// sending, because permission may have been withdrawn while a reading waited.
func (s sample) allowed(reads []string) sample {
	if !slices.Contains(reads, "uptime") {
		s.Uptime = nil
	}
	if !slices.Contains(reads, "cpu") {
		s.CPU = nil
	}
	if !slices.Contains(reads, "memory") {
		s.Memory = nil
	}
	if !slices.Contains(reads, "reboot") {
		s.Reboot = nil
	}
	if !slices.Contains(reads, "disks") {
		s.Disks = nil
	}
	if !slices.Contains(reads, "services") {
		s.Services = nil
	}
	return s
}

// collect reads only what is named in reads. The platform functions return nil when unsure.
func collect(ctx context.Context, reads []string) sample {
	ctx, cancel := context.WithTimeout(ctx, collectDeadline)
	defer cancel()
	var s sample
	for _, name := range reads {
		switch name {
		case "uptime":
			if v := readUptime(ctx); v != nil && *v >= 0 {
				s.Uptime = v
			}
		case "cpu":
			s.CPU = percent(readCPU(ctx))
		case "memory":
			s.Memory = percent(readMemory(ctx))
		case "disks":
			s.Disks = tidyDisks(readDisks(ctx))
		case "services":
			s.Services = tidyServices(readServices(ctx))
		case "reboot":
			s.Reboot = readReboot(ctx)
		}
	}
	return s
}

func percent(v *float64) *float64 {
	if v == nil || *v != *v { // NaN
		return nil
	}
	clamped := min(max(*v, 0), 100)
	return &clamped
}

func label(raw string) string {
	name := strings.TrimSpace(strings.Map(func(c rune) rune {
		if unicode.IsControl(c) || c == unicode.ReplacementChar {
			return -1
		}
		if c == '/' || c == '\\' {
			return '.'
		}
		return c
	}, raw))
	for units := utf16.Encode([]rune(name)); len(units) > maxLabel; units = utf16.Encode([]rune(name)) {
		r := []rune(name)
		name = strings.TrimSpace(string(r[:len(r)-1])) // the server counts UTF-16 units
	}
	return name
}

func tidyDisks(disks []disk) []disk {
	out := make([]disk, 0, len(disks))
	seen := map[string]bool{}
	for _, d := range disks {
		d.Name = label(d.Name)
		if d.Name == "" || seen[d.Name] || d.Total <= 0 || d.Used < 0 || d.Used > d.Total {
			continue
		}
		seen[d.Name] = true
		out = append(out, d)
	}
	// If a server has more disks than fit, keep the fullest ones.
	slices.SortStableFunc(out, func(a, b disk) int {
		return cmp.Compare(float64(b.Used)/float64(b.Total), float64(a.Used)/float64(a.Total))
	})
	out = out[:min(len(out), maxEntries)]
	slices.SortFunc(out, func(a, b disk) int { return cmp.Compare(a.Name, b.Name) })
	return out
}

func tidyServices(services []service) []service {
	rank := map[string]int{failed: 0, stopped: 1, waiting: 2, "unknown": 3, running: 4}
	out := make([]service, 0, len(services))
	seen := map[string]bool{}
	for _, s := range services {
		s.Name = label(s.Name)
		if _, ok := rank[s.State]; !ok {
			s.State = "unknown"
		}
		if s.Name == "" || seen[s.Name] {
			continue
		}
		seen[s.Name] = true
		out = append(out, s)
	}
	// If a server has more services than fit, keep the ones that need someone.
	slices.SortFunc(out, func(a, b service) int {
		return cmp.Or(cmp.Compare(rank[a.State], rank[b.State]), cmp.Compare(a.Name, b.Name))
	})
	return out[:min(len(out), maxEntries)]
}
