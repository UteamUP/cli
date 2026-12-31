package itagent

import "context"

const codesign = "/usr/bin/codesign"

// macOS reports a blocked program to the person, not to the program. Nothing is guessed here.
func blockedBy(error) string { return "" }

// nativeSignature asks macOS about the Developer ID signature and Apple's notarization.
func nativeSignature(ctx context.Context, program string) string {
	if _, err := tool(ctx, codesign, "--verify", "--strict", program); err != nil {
		return nativeInvalid
	}
	if _, err := tool(ctx, codesign, "--verify", "--strict", "-R=anchor apple generic and certificate leaf[field.1.2.840.113635.100.6.1.13]", program); err != nil {
		return nativeInvalid // signed, but not with a Developer ID
	}
	if _, err := tool(ctx, codesign, "--verify", "--strict", "-R=notarized", "--check-notarization", program); err != nil {
		return nativeUnconfirmed
	}
	return nativeValid
}
