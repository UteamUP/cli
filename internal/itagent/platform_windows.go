package itagent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const (
	keyStorage  = "windows" // DPAPI, bound to this computer
	adminHint   = "Open the terminal with \"Run as administrator\""
	serviceName = "UteamUPAgent"
	// Full control for SYSTEM and Administrators only, nothing inherited.
	privateACL = "O:BAG:BAD:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
)

var (
	kernel32         = windows.NewLazySystemDLL("kernel32.dll")
	getSystemTimes   = kernel32.NewProc("GetSystemTimes")
	globalMemory     = kernel32.NewProc("GlobalMemoryStatusEx")
	unbiasedTime     = kernel32.NewProc("QueryUnbiasedInterruptTime")
	dpapiDescription = "UteamUP agent"
)

func isAdmin() bool { return windows.GetCurrentProcessToken().IsElevated() }

func defaultPaths() (stateDir, program string, err error) {
	data, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		return "", "", err
	}
	files, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return "", "", err
	}
	return filepath.Join(data, "UteamUPAgent"), filepath.Join(files, "UteamUP Agent", "uteamup-agent.exe"), nil
}

func protect(data []byte) ([]byte, error)   { return dpapi(data, true) }
func unprotect(data []byte) ([]byte, error) { return dpapi(data, false) }

func dpapi(data []byte, seal bool) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("no data")
	}
	in, out := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}, windows.DataBlob{}
	flags := uint32(windows.CRYPTPROTECT_UI_FORBIDDEN)
	var err error
	if seal {
		name, nameErr := windows.UTF16PtrFromString(dpapiDescription)
		if nameErr != nil {
			return nil, nameErr
		}
		err = windows.CryptProtectData(&in, name, nil, 0, nil, flags|windows.CRYPTPROTECT_LOCAL_MACHINE, &out)
	} else {
		err = windows.CryptUnprotectData(&in, nil, nil, 0, nil, flags, &out)
	}
	if err != nil {
		return nil, err
	}
	plain := unsafe.Slice(out.Data, out.Size)
	result := append([]byte(nil), plain...)
	clear(plain)
	_, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return result, nil
}

func createPrivateDir(dir string) error {
	descriptor, err := windows.SecurityDescriptorFromString(privateACL)
	if err != nil {
		return err
	}
	path, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	attributes := windows.SecurityAttributes{SecurityDescriptor: descriptor}
	attributes.Length = uint32(unsafe.Sizeof(attributes))
	if err = windows.CreateDirectory(path, &attributes); errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return nil // checkPrivateDir decides whether it can be trusted
	}
	return err
}

// checkPrivateDir matters because any user may create folders in ProgramData. A folder that
// someone else prepared, or a link, is refused.
func checkPrivateDir(dir string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	unsafeDir := fmt.Errorf("%s must be a folder only administrators can open", dir)
	if !info.IsDir() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return unsafeDir
	}
	descriptor, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	owner, _, err := descriptor.Owner()
	if err != nil || !administrative(owner) {
		return unsafeDir
	}
	dacl, _, err := descriptor.DACL()
	if err != nil || dacl == nil {
		return unsafeDir
	}
	for i := range uint32(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if windows.GetAce(dacl, i, &ace) != nil || ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE ||
			!administrative((*windows.SID)(unsafe.Pointer(&ace.SidStart))) {
			return unsafeDir
		}
	}
	return nil
}

func administrative(sid *windows.SID) bool {
	return sid != nil && (sid.IsWellKnown(windows.WinLocalSystemSid) || sid.IsWellKnown(windows.WinBuiltinAdministratorsSid))
}

// Program Files already lets only administrators write. New folders inherit that.
func createProgramDir(dir string) error {
	if err := os.Mkdir(dir, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return fmt.Errorf("%s is not a normal folder", dir)
	}
	return nil
}

func lockFile(path string) (func(), error) {
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	err = windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
		0, 1, 0, &windows.Overlapped{})
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	return func() { _ = file.Close() }, nil
}

func processCPU() time.Duration {
	var created, exited, kernel, user windows.Filetime
	if windows.GetProcessTimes(windows.CurrentProcess(), &created, &exited, &kernel, &user) != nil {
		return 0
	}
	return time.Duration(ticks(kernel)+ticks(user)) * 100
}

func ticks(t windows.Filetime) uint64 { return uint64(t.HighDateTime)<<32 | uint64(t.LowDateTime) }

func machineID(context.Context) (string, error) {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Cryptography`, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return "", err
	}
	defer key.Close()
	id, _, err := key.GetStringValue("MachineGuid")
	if err != nil || id == "" {
		return "", errors.New("no machine identity")
	}
	return machineHash(strings.ToLower(id)), nil
}

// With Fast Startup, "shut down" is a hibernation and the counter keeps running. When the
// computer has slept since it started, the number would mislead, so it is left out.
func readUptime(context.Context) *int64 {
	since := windows.DurationSinceBoot()
	var awake uint64
	if ok, _, _ := unbiasedTime.Call(uintptr(unsafe.Pointer(&awake))); ok == 0 {
		return nil
	}
	if since-time.Duration(awake)*100 > time.Minute {
		return nil
	}
	seconds := int64(since / time.Second)
	return &seconds
}

func systemTicks() (cpuTicks, bool) {
	var idle, kernel, user windows.Filetime
	ok, _, _ := getSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
	return cpuTicks{idle: ticks(idle), total: ticks(kernel) + ticks(user)}, ok != 0 // kernel time includes idle time
}

func readCPU(ctx context.Context) *float64 {
	first, ok := systemTicks()
	if !ok {
		return nil
	}
	select {
	case <-ctx.Done():
		return nil
	case <-time.After(time.Second):
	}
	second, ok := systemTicks()
	if !ok {
		return nil
	}
	return second.busySince(first)
}

func readMemory(context.Context) *float64 {
	status := struct {
		length, load                                                                                         uint32
		total, available, pageTotal, pageAvailable, virtualTotal, virtualAvailable, extendedVirtualAvailable uint64
	}{}
	status.length = uint32(unsafe.Sizeof(status))
	if ok, _, _ := globalMemory.Call(uintptr(unsafe.Pointer(&status))); ok == 0 || status.total == 0 {
		return nil
	}
	v := 100 * (1 - float64(status.available)/float64(status.total))
	return &v
}

// readDisks lists volumes, not drive letters, so disks mounted in a folder are included.
func readDisks(ctx context.Context) []disk {
	name := make([]uint16, windows.MAX_PATH+1)
	find, err := windows.FindFirstVolume(&name[0], uint32(len(name)))
	if err != nil {
		return nil
	}
	defer windows.FindVolumeClose(find)
	var out []disk
	for ctx.Err() == nil {
		if d := readVolume(&name[0]); d != nil {
			out = append(out, *d)
		}
		if windows.FindNextVolume(find, &name[0], uint32(len(name))) != nil {
			break
		}
	}
	return out
}

func readVolume(volume *uint16) *disk {
	if windows.GetDriveType(volume) != windows.DRIVE_FIXED {
		return nil
	}
	paths := make([]uint16, 4096)
	var length uint32
	if windows.GetVolumePathNamesForVolumeName(volume, &paths[0], uint32(len(paths)), &length) != nil {
		return nil
	}
	first := windows.UTF16ToString(paths)
	if first == "" { // recovery and boot partitions
		return nil
	}
	var available, total, free uint64
	if windows.GetDiskFreeSpaceEx(volume, &available, &total, &free) != nil || total == 0 || free > total {
		return nil // for example a locked BitLocker disk
	}
	name := strings.TrimSuffix(first, `\`)
	if len(name) != 2 { // mounted in a folder: use the label, never the path
		text := make([]uint16, windows.MAX_PATH+1)
		_ = windows.GetVolumeInformation(volume, &text[0], uint32(len(text)), nil, nil, nil, nil, 0)
		id := windows.UTF16PtrToString(volume)
		if at := strings.IndexByte(id, '{'); at >= 0 && len(id) >= at+9 {
			id = id[at+1 : at+9]
		}
		name = strings.TrimSpace(windows.UTF16ToString(text) + " (" + id + ")")
	}
	return &disk{Name: name, Total: int64(total), Used: int64(total - free)}
}

func readServices(ctx context.Context) []service {
	manager, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT|windows.SC_MANAGER_ENUMERATE_SERVICE)
	if err != nil {
		return nil
	}
	defer windows.CloseServiceHandle(manager)
	var needed, count uint32
	var buffer []byte
	for {
		var data *byte
		if len(buffer) > 0 {
			data = &buffer[0]
		}
		err = windows.EnumServicesStatusEx(manager, windows.SC_ENUM_PROCESS_INFO, windows.SERVICE_WIN32, windows.SERVICE_STATE_ALL,
			data, uint32(len(buffer)), &needed, &count, nil, nil)
		if err == nil {
			break
		}
		if !errors.Is(err, windows.ERROR_MORE_DATA) || needed == 0 || len(buffer) > 4<<20 {
			return nil
		}
		buffer = make([]byte, len(buffer)+int(needed)+1024)
	}
	if count == 0 {
		return nil
	}
	uptime := int64(windows.DurationSinceBoot() / time.Second)
	var out []service
	for _, entry := range unsafe.Slice((*windows.ENUM_SERVICE_STATUS_PROCESS)(unsafe.Pointer(&buffer[0])), count) {
		if ctx.Err() != nil {
			return nil
		}
		status := entry.ServiceStatusProcess
		// ServiceName is the fixed key name. The display name is translated.
		w := winService{name: windows.UTF16PtrToString(entry.ServiceName), kind: status.ServiceType,
			state: status.CurrentState, exitCode: status.Win32ExitCode}
		if w.state != winRunning && !startSettings(manager, entry.ServiceName, &w) {
			w.state = 0 // not allowed to look
		}
		if s, ok := w.classify(uptime); ok {
			if w.state == 0 {
				s.State = "unknown"
			}
			out = append(out, s)
		}
	}
	return out
}

func startSettings(manager windows.Handle, name *uint16, w *winService) bool {
	handle, err := windows.OpenService(manager, name, windows.SERVICE_QUERY_CONFIG)
	if err != nil {
		return false
	}
	defer windows.CloseServiceHandle(handle)
	aligned := make([]uint64, 1024) // the API allows at most 8 KB
	buffer, size := (*byte)(unsafe.Pointer(&aligned[0])), uint32(len(aligned)*8)
	var needed uint32
	if windows.QueryServiceConfig(handle, (*windows.QUERY_SERVICE_CONFIG)(unsafe.Pointer(buffer)), size, &needed) != nil {
		return false
	}
	w.start = (*windows.QUERY_SERVICE_CONFIG)(unsafe.Pointer(buffer)).StartType
	if windows.QueryServiceConfig2(handle, windows.SERVICE_CONFIG_DELAYED_AUTO_START_INFO, buffer, size, &needed) == nil {
		w.delayed = *(*uint32)(unsafe.Pointer(buffer)) != 0
	}
	if windows.QueryServiceConfig2(handle, windows.SERVICE_CONFIG_TRIGGER_INFO, buffer, size, &needed) == nil {
		w.triggers = *(*uint32)(unsafe.Pointer(buffer)) != 0
	}
	return true
}

func readReboot(context.Context) *bool {
	pending := false
	for _, path := range []string{
		`SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending`,
		`SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update\RebootRequired`,
	} {
		key, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE|registry.WOW64_64KEY)
		if err == nil {
			_ = key.Close()
			pending = true
		} else if !errors.Is(err, registry.ErrNotExist) {
			return nil
		}
	}
	return &pending
}

type windowsServices struct{}

func newServiceManager() serviceManager { return windowsServices{} }

func (windowsServices) supported() error { return nil }

func withService(action func(*mgr.Service) error) error {
	manager, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer manager.Disconnect()
	s, err := manager.OpenService(serviceName)
	if err != nil {
		return err
	}
	defer s.Close()
	return action(s)
}

func (windowsServices) install(program string) error {
	manager, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer manager.Disconnect()
	s, err := manager.CreateService(serviceName, program, mgr.Config{
		DisplayName: "UteamUP server agent", Description: "Sends the readings your IT manager allowed to UteamUP. It never runs commands.",
		StartType: mgr.StartAutomatic, DelayedAutoStart: true, ErrorControl: mgr.ErrorNormal,
	}, "it", "agent", "run")
	if err != nil {
		return err
	}
	defer s.Close()
	restart := mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: 30 * time.Second}
	if err = s.SetRecoveryActions([]mgr.RecoveryAction{restart, restart, restart}, 86400); err != nil {
		return err
	}
	return s.SetRecoveryActionsOnNonCrashFailures(true)
}

func (windowsServices) start() error {
	return withService(func(s *mgr.Service) error { return s.Start() })
}

func (windowsServices) stop() error {
	return withService(func(s *mgr.Service) error {
		status, err := s.Query()
		if err != nil || status.State == svc.Stopped {
			return err
		}
		if _, err = s.Control(svc.Stop); err != nil && !errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) {
			return err
		}
		for range 150 {
			if status, err = s.Query(); err != nil || status.State == svc.Stopped {
				return err
			}
			time.Sleep(200 * time.Millisecond)
		}
		return errors.New("the service is still stopping")
	})
}

func (w windowsServices) uninstall() error {
	err := w.stop()
	if err == nil {
		err = withService(func(s *mgr.Service) error { return s.Delete() })
	}
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return nil
	}
	return err
}

func (windowsServices) state() string {
	state := "unknown"
	err := withService(func(s *mgr.Service) error {
		status, err := s.Query()
		if err == nil && status.State == svc.Running {
			state = running
		} else if err == nil {
			state = stopped
		}
		return err
	})
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return "not installed"
	}
	return state
}

type handler struct{ dir, version string }

func (h handler) Execute(_ []string, requests <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	changes <- svc.Status{State: svc.StartPending}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Run(ctx, h.dir, h.version) }()
	current := svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	changes <- current
	for {
		select {
		case err := <-done:
			if err != nil && !Stopped(err) {
				return false, 1 // Windows restarts the service
			}
			return false, 0
		case request := <-requests:
			switch request.Cmd {
			case svc.Interrogate:
				changes <- current
			case svc.Stop, svc.Shutdown:
				changes <- svc.Status{State: svc.StopPending, WaitHint: 20000}
				cancel()
				select {
				case <-done:
				case <-time.After(15 * time.Second):
				}
				return false, 0
			}
		}
	}
}

// RunService answers the Windows service manager, or runs in the terminal for testing.
func RunService(ctx context.Context, dir, version string) error {
	_ = windows.SetPriorityClass(windows.CurrentProcess(), windows.BELOW_NORMAL_PRIORITY_CLASS)
	isService, err := svc.IsWindowsService()
	if err != nil {
		return err
	}
	if !isService {
		return Run(ctx, dir, version)
	}
	return svc.Run(serviceName, handler{dir, version})
}
