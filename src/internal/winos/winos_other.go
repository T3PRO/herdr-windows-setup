//go:build !windows

package winos

import (
	"context"
	"errors"
	"io"
	"os/exec"
)

const IsWindows = false

var errNotWindows = errors.New("not running on Windows")

func OSBuild() uint32                    { return 0 }
func PrefersLight() bool                 { return false }
func KnownFolder(which string) string    { return "" }
func PowerShellPath() string             { return "powershell" }
func FindWT(e Env) string                { return "" }
func FindBrowser(e Env) (string, string) { return "", "" }
func OpenAppWindow(browser, url, profileDir string, w, h int) (*exec.Cmd, error) {
	return nil, errNotWindows
}
func OpenDefaultBrowser(url string) error { return errNotWindows }
func BroadcastFontChange()                {}
func BroadcastEnvChange()                 {}
func RegisterFont(dst, regName string) (bool, error) {
	return false, errNotWindows
}
func RemoveFont(destDir, installName, regName string) {}
func FontRegistered(regName string) bool              { return false }
func CreateShortcut(lnkPath, target, args, workDir, iconPath string, iconIndex int, desc string) error {
	return errNotWindows
}

type UninstallInfo struct {
	Name, Version, Publisher, Location, Icon, Command string
	SizeKB                                            uint32
}

func SetUninstallEntry(u UninstallInfo) error         { return errNotWindows }
func DeleteUninstallEntry()                           {}
func AddToUserPath(dir string) (bool, error)          { return false, errNotWindows }
func RemoveFromUserPath(dir string) (bool, error)     { return false, errNotWindows }
func AttachParentConsole()                            {}
func ShowInfo(title, text string)                     {}
func Confirm(title, text string) bool                 { return true }
func ShowError(title, text string)                    {}
func ScheduleSelfDelete(dir string) error             { return errNotWindows }
func StartDetached(name string, args ...string) error { return exec.Command(name, args...).Start() }
func StartDetachedHidden(name string, args ...string) error {
	return exec.Command(name, args...).Start()
}

func RunHidden(ctx context.Context, dir string, out io.Writer, name string, args ...string) (int, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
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
