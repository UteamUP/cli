//go:build !windows

package itagent

import "context"

// RunService runs the agent until ctx ends. systemd, OpenRC and launchd need nothing more.
func RunService(ctx context.Context, dir, version string) error { return Run(ctx, dir, version) }
