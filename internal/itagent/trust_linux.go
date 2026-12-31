package itagent

import "context"

// Linux answers a program blocked by SELinux with "permission denied", which has many other
// causes. The audit log would tell them apart, but the agent never reads logs.
func blockedBy(error) string { return "" }

// On Linux the signature is on the .deb or .rpm, and apt or dnf checks it while installing.
func nativeSignature(context.Context, string) string { return nativePackage }
