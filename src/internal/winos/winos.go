package winos

import (
	"os"
	"path/filepath"
)

type Env struct {
	AppData      string
	LocalAppData string
	UserProfile  string
	Temp         string
}

func CurrentEnv() Env {
	e := Env{
		AppData:      os.Getenv("APPDATA"),
		LocalAppData: os.Getenv("LOCALAPPDATA"),
		UserProfile:  os.Getenv("USERPROFILE"),
		Temp:         os.TempDir(),
	}
	home, _ := os.UserHomeDir()
	if e.UserProfile == "" {
		e.UserProfile = home
	}
	if e.AppData == "" {
		e.AppData = filepath.Join(e.UserProfile, "AppData", "Roaming")
	}
	if e.LocalAppData == "" {
		e.LocalAppData = filepath.Join(e.UserProfile, "AppData", "Local")
	}
	return e
}

func (e Env) HerdrHome() string {
	if v := os.Getenv("HERDR_HOME"); v != "" {
		return v
	}
	return filepath.Join(e.UserProfile, ".herdr")
}

func Exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
