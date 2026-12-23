package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"

	"herdrwin/internal/winos"
)

const (
	ProfileName  = "Herdr"
	FragmentApp  = "HerdrSetup"
	ProductName  = "Herdr (my setup)"
	ToolsVersion = "1.0.0"
)

type Paths struct {
	Env         winos.Env
	CfgDir      string
	ConfigTOML  string
	StateFile   string
	UserThemes  string
	InstallDir  string
	FontsDir    string
	FragmentDir string
	HerdrHome   string
	ExeHint     string
}

func NewPaths(e winos.Env) Paths {
	cfg := filepath.Join(e.AppData, "herdr")
	return Paths{
		Env:         e,
		CfgDir:      cfg,
		ConfigTOML:  filepath.Join(cfg, "config.toml"),
		StateFile:   filepath.Join(cfg, "appearance.json"),
		UserThemes:  filepath.Join(cfg, "themes"),
		InstallDir:  filepath.Join(e.LocalAppData, "Programs", "HerdrSetup"),
		FontsDir:    filepath.Join(e.LocalAppData, "Microsoft", "Windows", "Fonts"),
		FragmentDir: filepath.Join(e.LocalAppData, "Microsoft", "Windows Terminal", "Fragments", FragmentApp),
		HerdrHome:   e.HerdrHome(),
	}
}

func (p Paths) FragmentFile() string { return filepath.Join(p.FragmentDir, "herdr.json") }
func (p Paths) ManifestFile() string { return filepath.Join(p.InstallDir, "install.json") }
func (p Paths) LaunchExe() string    { return filepath.Join(p.InstallDir, "herdr-launch.exe") }
func (p Paths) ThemeExe() string     { return filepath.Join(p.InstallDir, "herdr-theme.exe") }
func (p Paths) IconFile() string     { return filepath.Join(p.InstallDir, "herdr.ico") }
func (p Paths) AppIconFile() string  { return filepath.Join(p.InstallDir, "herdr-appearance.ico") }
func (p Paths) UIProfileDir() string { return filepath.Join(p.InstallDir, "ui-profile") }

func (p Paths) ReleasesDir() string {
	return filepath.Join(p.HerdrHome, "packages", "standalone", "releases")
}

func (p Paths) HerdrExe() string {
	cands := []string{
		p.ExeHint,
		filepath.Join(p.Env.LocalAppData, "Programs", "Herdr", "bin", "herdr.exe"),
		filepath.Join(p.HerdrHome, "packages", "standalone", "current", "herdr.exe"),
	}
	for _, c := range cands {
		if c != "" && winos.Exists(c) {
			return c
		}
	}
	matches, _ := filepath.Glob(filepath.Join(p.ReleasesDir(), "*", "herdr.exe"))
	if len(matches) > 0 {
		sort.Slice(matches, func(i, j int) bool {
			a, _ := os.Stat(matches[i])
			b, _ := os.Stat(matches[j])
			if a == nil || b == nil {
				return matches[i] > matches[j]
			}
			return a.ModTime().After(b.ModTime())
		})
		return matches[0]
	}
	if lp, err := exec.LookPath("herdr.exe"); err == nil {
		return lp
	}
	return ""
}

func (p Paths) WTSettingsFiles() []string {
	l := p.Env.LocalAppData
	cands := []string{
		filepath.Join(l, "Packages", "Microsoft.WindowsTerminal_8wekyb3d8bbwe", "LocalState", "settings.json"),
		filepath.Join(l, "Packages", "Microsoft.WindowsTerminalPreview_8wekyb3d8bbwe", "LocalState", "settings.json"),
		filepath.Join(l, "Packages", "Microsoft.WindowsTerminalCanary_8wekyb3d8bbwe", "LocalState", "settings.json"),
		filepath.Join(l, "Microsoft", "Windows Terminal", "settings.json"),
	}
	var out []string
	for _, c := range cands {
		if winos.Exists(c) {
			out = append(out, c)
		}
	}
	return out
}
