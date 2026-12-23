//go:build windows

package winos

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	modOle32                = windows.NewLazySystemDLL("ole32.dll")
	procCoCreateInstance    = modOle32.NewProc("CoCreateInstance")
	modGdi32                = windows.NewLazySystemDLL("gdi32.dll")
	procAddFontResourceW    = modGdi32.NewProc("AddFontResourceW")
	procRemoveFontResourceW = modGdi32.NewProc("RemoveFontResourceW")
	modUser32               = windows.NewLazySystemDLL("user32.dll")
	procSendMessageTimeout  = modUser32.NewProc("SendMessageTimeoutW")
	procMessageBox          = modUser32.NewProc("MessageBoxW")
	modKernel32             = windows.NewLazySystemDLL("kernel32.dll")
	procAttachConsole       = modKernel32.NewProc("AttachConsole")
)

const IsWindows = true

func OSBuild() uint32 {
	return windows.RtlGetVersion().BuildNumber
}

func PrefersLight() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return true
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	if err != nil {
		return true
	}
	return v != 0
}

func KnownFolder(which string) string {
	var id *windows.KNOWNFOLDERID
	switch which {
	case "Desktop":
		id = windows.FOLDERID_Desktop
	case "Programs":
		id = windows.FOLDERID_Programs
	default:
		return ""
	}
	p, err := windows.KnownFolderPath(id, windows.KF_FLAG_DEFAULT)
	if err != nil {
		return ""
	}
	return p
}

func hideWindow() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

func RunHidden(ctx context.Context, dir string, out io.Writer, name string, args ...string) (int, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.SysProcAttr = hideWindow()
	cmd.Stdout = out
	cmd.Stderr = out
	err := cmd.Run()
	if err == nil {
		return 0, nil
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), err
	}
	return -1, err
}

func StartDetached(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: false, CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func StartDetachedHidden(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_NO_WINDOW}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func PowerShellPath() string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
}

func FindWT(e Env) string {
	cands := []string{filepath.Join(e.LocalAppData, "Microsoft", "WindowsApps", "wt.exe")}
	for _, c := range cands {
		if Exists(c) {
			return c
		}
	}
	if p, err := exec.LookPath("wt.exe"); err == nil {
		return p
	}
	return ""
}

func appPath(exe string) string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\`+exe, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, err := k.GetStringValue("")
	if err != nil {
		return ""
	}
	v = strings.Trim(v, `"`)
	if Exists(v) {
		return v
	}
	return ""
}

func FindBrowser(e Env) (string, string) {
	pf, pf86 := os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")
	edge := []string{
		filepath.Join(pf86, "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(pf, "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(e.LocalAppData, "Microsoft", "Edge", "Application", "msedge.exe"),
	}
	for _, c := range edge {
		if c != "" && Exists(c) {
			return c, "edge"
		}
	}
	if p := appPath("msedge.exe"); p != "" {
		return p, "edge"
	}
	chrome := []string{
		filepath.Join(pf, "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(pf86, "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(e.LocalAppData, "Google", "Chrome", "Application", "chrome.exe"),
	}
	for _, c := range chrome {
		if c != "" && Exists(c) {
			return c, "chrome"
		}
	}
	if p := appPath("chrome.exe"); p != "" {
		return p, "chrome"
	}
	return "", ""
}

func OpenAppWindow(browser, url, profileDir string, w, h int) (*exec.Cmd, error) {
	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		return nil, err
	}
	cmd := exec.Command(browser,
		"--app="+url,
		"--user-data-dir="+profileDir,
		fmt.Sprintf("--window-size=%d,%d", w, h),
		"--no-first-run", "--no-default-browser-check", "--disable-sync", "--disable-features=Translate")
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}

func OpenDefaultBrowser(url string) error {
	return StartDetachedHidden(filepath.Join(os.Getenv("SystemRoot"), "System32", "rundll32.exe"), "url.dll,FileProtocolHandler", url)
}

func broadcast(msg uintptr, lparam uintptr) {
	var res uintptr
	procSendMessageTimeout.Call(0xFFFF, msg, 0, lparam, 0x0002, 1500, uintptr(unsafe.Pointer(&res)))
}

func BroadcastFontChange() { broadcast(0x001D, 0) }

func BroadcastEnvChange() {
	p, _ := windows.UTF16PtrFromString("Environment")
	broadcast(0x001A, uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
}

const fontsKey = `Software\Microsoft\Windows NT\CurrentVersion\Fonts`

func RegisterFont(dst, regName string) (bool, error) {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, fontsKey, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return false, err
	}
	defer k.Close()
	if cur, _, err := k.GetStringValue(regName); err == nil && strings.EqualFold(cur, dst) {
		return false, nil
	}
	if err := k.SetStringValue(regName, dst); err != nil {
		return false, err
	}
	p, _ := windows.UTF16PtrFromString(dst)
	procAddFontResourceW.Call(uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
	return true, nil
}

func RemoveFont(destDir, installName, regName string) {
	dst := filepath.Join(destDir, installName)
	if k, err := registry.OpenKey(registry.CURRENT_USER, fontsKey, registry.SET_VALUE); err == nil {
		_ = k.DeleteValue(regName)
		k.Close()
	}
	p, _ := windows.UTF16PtrFromString(dst)
	procRemoveFontResourceW.Call(uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
	if err := os.Remove(dst); err != nil && Exists(dst) {
		_ = windows.MoveFileEx(p, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT)
	}
}

func FontRegistered(regName string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, fontsKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(regName)
	return err == nil
}

var (
	clsidShellLink  = windows.GUID{Data1: 0x00021401, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIShellLinkW  = windows.GUID{Data1: 0x000214F9, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIPersistFile = windows.GUID{Data1: 0x0000010b, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

type comObj struct{ p unsafe.Pointer }

func (o comObj) call(idx uintptr, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(o.p)
	fn := *(*uintptr)(unsafe.Add(vtbl, idx*unsafe.Sizeof(uintptr(0))))
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, uintptr(o.p))
	all = append(all, args...)
	r, _, _ := syscall.SyscallN(fn, all...)
	return r
}

func (o comObj) release() { o.call(2) }

func u16(s string) *uint16 {
	p, _ := windows.UTF16PtrFromString(s)
	return p
}

func CreateShortcut(lnkPath, target, args, workDir, iconPath string, iconIndex int, desc string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := os.MkdirAll(filepath.Dir(lnkPath), 0o755); err != nil {
		return err
	}
	initErr := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED)
	if initErr == nil || initErr == syscall.Errno(1) {
		defer windows.CoUninitialize()
	}
	var raw unsafe.Pointer
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidShellLink)), 0, uintptr(windows.CLSCTX_INPROC_SERVER),
		uintptr(unsafe.Pointer(&iidIShellLinkW)), uintptr(unsafe.Pointer(&raw)))
	if hr != 0 {
		return fmt.Errorf("CoCreateInstance(ShellLink) failed: 0x%08x", uint32(hr))
	}
	link := comObj{raw}
	defer link.release()
	check := func(what string, r uintptr) error {
		if r != 0 {
			return fmt.Errorf("%s failed: 0x%08x", what, uint32(r))
		}
		return nil
	}
	pTarget, pArgs, pWork, pIcon, pDesc := u16(target), u16(args), u16(workDir), u16(iconPath), u16(desc)
	if err := check("SetPath", link.call(20, uintptr(unsafe.Pointer(pTarget)))); err != nil {
		return err
	}
	if args != "" {
		if err := check("SetArguments", link.call(11, uintptr(unsafe.Pointer(pArgs)))); err != nil {
			return err
		}
	}
	if workDir != "" {
		if err := check("SetWorkingDirectory", link.call(9, uintptr(unsafe.Pointer(pWork)))); err != nil {
			return err
		}
	}
	if iconPath != "" {
		if err := check("SetIconLocation", link.call(17, uintptr(unsafe.Pointer(pIcon)), uintptr(iconIndex))); err != nil {
			return err
		}
	}
	if desc != "" {
		if err := check("SetDescription", link.call(7, uintptr(unsafe.Pointer(pDesc)))); err != nil {
			return err
		}
	}
	var pfRaw unsafe.Pointer
	if err := check("QueryInterface(IPersistFile)", link.call(0, uintptr(unsafe.Pointer(&iidIPersistFile)), uintptr(unsafe.Pointer(&pfRaw)))); err != nil {
		return err
	}
	pf := comObj{pfRaw}
	defer pf.release()
	pPath := u16(lnkPath)
	err := check("IPersistFile.Save", pf.call(6, uintptr(unsafe.Pointer(pPath)), 1))
	runtime.KeepAlive(pTarget)
	runtime.KeepAlive(pArgs)
	runtime.KeepAlive(pWork)
	runtime.KeepAlive(pIcon)
	runtime.KeepAlive(pDesc)
	runtime.KeepAlive(pPath)
	return err
}

const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\HerdrSetup`

type UninstallInfo struct {
	Name, Version, Publisher, Location, Icon, Command string
	SizeKB                                            uint32
}

func SetUninstallEntry(u UninstallInfo) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	for name, val := range map[string]string{
		"DisplayName": u.Name, "DisplayVersion": u.Version, "Publisher": u.Publisher,
		"InstallLocation": u.Location, "DisplayIcon": u.Icon, "UninstallString": u.Command,
	} {
		if err := k.SetStringValue(name, val); err != nil {
			return err
		}
	}
	_ = k.SetDWordValue("NoModify", 1)
	_ = k.SetDWordValue("NoRepair", 1)
	_ = k.SetDWordValue("EstimatedSize", u.SizeKB)
	return nil
}

func DeleteUninstallEntry() {
	_ = registry.DeleteKey(registry.CURRENT_USER, uninstallKey)
}

func normDir(s string) string {
	s = strings.Trim(strings.TrimSpace(s), `"`)
	return strings.ToLower(strings.TrimRight(s, `\`))
}

func AddToUserPath(dir string) (bool, error) {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, err
	}
	defer k.Close()
	cur, typ, err := k.GetStringValue("Path")
	if err != nil {
		cur, typ = "", registry.EXPAND_SZ
	}
	want := normDir(dir)
	for _, part := range strings.Split(cur, ";") {
		if part != "" && normDir(part) == want {
			return false, nil
		}
	}
	val := dir
	if cur != "" {
		val = dir + ";" + cur
	}
	if typ == registry.SZ {
		err = k.SetStringValue("Path", val)
	} else {
		err = k.SetExpandStringValue("Path", val)
	}
	return err == nil, err
}

func RemoveFromUserPath(dir string) (bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, nil
	}
	defer k.Close()
	cur, typ, err := k.GetStringValue("Path")
	if err != nil {
		return false, nil
	}
	want := normDir(dir)
	var keep []string
	removed := false
	for _, part := range strings.Split(cur, ";") {
		if part != "" && normDir(part) == want {
			removed = true
			continue
		}
		keep = append(keep, part)
	}
	if !removed {
		return false, nil
	}
	val := strings.Join(keep, ";")
	if typ == registry.SZ {
		err = k.SetStringValue("Path", val)
	} else {
		err = k.SetExpandStringValue("Path", val)
	}
	return err == nil, err
}

func AttachParentConsole() {
	r, _, _ := procAttachConsole.Call(^uintptr(0))
	if r == 0 {
		return
	}
	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout, os.Stderr = f, f
	}
	if f, err := os.OpenFile("CONIN$", os.O_RDONLY, 0); err == nil {
		os.Stdin = f
	}
}

func ShowError(title, text string) {
	procMessageBox.Call(0, uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16(title))), 0x10)
}

func ShowInfo(title, text string) {
	procMessageBox.Call(0, uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16(title))), 0x40)
}

func Confirm(title, text string) bool {
	r, _, _ := procMessageBox.Call(0, uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16(title))), 0x24)
	return r == 6
}

func ScheduleSelfDelete(dir string) error {
	sys := filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	cmd := exec.Command(sys)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_NO_WINDOW,
		CmdLine:       fmt.Sprintf(`"%s" /d /s /c "ping -n 4 127.0.0.1 >nul & rmdir /s /q "%s""`, sys, dir),
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
