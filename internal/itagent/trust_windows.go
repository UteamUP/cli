package itagent

import (
	"context"
	"errors"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func blockedBy(err error) string {
	var code syscall.Errno
	if !errors.As(err, &code) {
		return ""
	}
	return windowsBlock(uint32(code))
}

// nativeSignature asks Windows about the Authenticode signature, its time stamp and revocation.
func nativeSignature(_ context.Context, program string) string {
	path, err := windows.UTF16PtrFromString(program)
	if err != nil {
		return nativeInvalid
	}
	file := &windows.WinTrustFileInfo{Size: uint32(unsafe.Sizeof(windows.WinTrustFileInfo{})), FilePath: path}
	data := &windows.WinTrustData{
		Size:                            uint32(unsafe.Sizeof(windows.WinTrustData{})),
		UIChoice:                        windows.WTD_UI_NONE,
		RevocationChecks:                windows.WTD_REVOKE_WHOLECHAIN,
		UnionChoice:                     windows.WTD_CHOICE_FILE,
		FileOrCatalogOrBlobOrSgnrOrCert: unsafe.Pointer(file),
		StateAction:                     windows.WTD_STATEACTION_VERIFY,
	}
	err = windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, data)
	data.StateAction = windows.WTD_STATEACTION_CLOSE
	_ = windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, data)
	if err == nil {
		return nativeValid
	}
	var code syscall.Errno
	if !errors.As(err, &code) {
		return nativeInvalid
	}
	switch windows.Handle(code) {
	case windows.Handle(windows.CERT_E_REVOKED), windows.Handle(windows.CRYPT_E_REVOKED):
		return nativeRevoked
	case windows.Handle(windows.CERT_E_REVOCATION_FAILURE), windows.Handle(windows.CRYPT_E_REVOCATION_OFFLINE),
		windows.Handle(windows.CRYPT_E_NO_REVOCATION_CHECK):
		return nativeUnconfirmed
	}
	return nativeInvalid
}
