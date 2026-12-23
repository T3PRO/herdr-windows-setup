package app

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"herdrwin/internal/theme"
	"herdrwin/internal/winos"
)

type InstallOptions struct {
	Herdr        bool     `json:"herdr"`
	Fonts        bool     `json:"fonts"`
	Look         bool     `json:"look"`
	StartMenu    bool     `json:"start_menu"`
	Desktop      bool     `json:"desktop"`
	InstallWT    bool     `json:"install_wt"`
	Integrations []string `json:"integrations"`
}

type Pinned struct {
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

type Manifest struct {
	ToolsVersion string    `json:"tools_version"`
	HerdrVersion string    `json:"herdr_version"`
	InstalledAt  string    `json:"installed_at"`
	Shortcuts    []string  `json:"shortcuts"`
	Fonts        []FontRef `json:"fonts"`
	ToolsOnPath  bool      `json:"tools_on_path"`
}

type FontRef struct {
	Install string `json:"install"`
	Reg     string `json:"reg"`
}

type Installer struct {
	C   *Ctx
	Src fs.FS
	Log func(string)

	toolsOnPath bool
}

var agentDirs = map[string]string{"claude": ".claude", "codex": ".codex", "antigravity-cli": ".gemini"}
var agentOrder = []string{"claude", "codex", "antigravity-cli"}

func (c *Ctx) DetectAgents() []string {
	out := []string{}
	for _, id := range agentOrder {
		if winos.Exists(filepath.Join(c.P.Env.UserProfile, agentDirs[id])) {
			out = append(out, id)
		}
	}
	return out
}

func (c *Ctx) DefaultOptions() InstallOptions {
	return InstallOptions{
		Herdr: true, Fonts: true, Look: true, StartMenu: true, Desktop: false,
		InstallWT:    winos.FindWT(c.P.Env) == "" && winos.IsWindows,
		Integrations: c.DetectAgents(),
	}
}

func (in *Installer) logf(format string, a ...any) {
	if in.Log != nil {
		in.Log(fmt.Sprintf(format, a...))
	}
}

func (in *Installer) readPinned() (Pinned, error) {
	var p Pinned
	raw, err := fs.ReadFile(in.Src, "herdr/pinned.json")
	if err != nil {
		return p, err
	}
	return p, json.Unmarshal(raw, &p)
}

func sha256Hex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

var versionRe = regexp.MustCompile(`(\d+)\.(\d+)\.(\d+)`)

func parseVersion(s string) [3]int {
	m := versionRe.FindStringSubmatch(s)
	var v [3]int
	if m == nil {
		return v
	}
	for i := 0; i < 3; i++ {
		fmt.Sscanf(m[i+1], "%d", &v[i])
	}
	return v
}

func versionLess(a, b [3]int) bool {
	for i := 0; i < 3; i++ {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

func (c *Ctx) HerdrProbe() (string, string) {
	exe := c.P.HerdrExe()
	if exe == "" {
		return "", "herdr.exe was not found"
	}
	out, code, err := c.runTimeout(15*time.Second, exe, "--version")
	out = strings.TrimSpace(out)
	if err != nil || code != 0 {
		return "", fmt.Sprintf("%s exited with code %d (%v) %s", exe, code, err, out)
	}
	if m := versionRe.FindString(out); m != "" {
		return m, ""
	}
	return "", fmt.Sprintf("%s printed no version number: %q", exe, out)
}

func (c *Ctx) HerdrVersion() string {
	v, _ := c.HerdrProbe()
	return v
}

func (in *Installer) Run(o InstallOptions) error {
	c := in.C
	total := 8
	step := 0
	next := func(title string) {
		step++
		in.logf("[%d/%d] %s", step, total, title)
	}
	if winos.IsWindows && winos.OSBuild() < 17763 {
		return errors.New("Windows 10 version 1809 or newer is required")
	}
	if err := os.MkdirAll(c.P.InstallDir, 0o755); err != nil {
		return fmt.Errorf("cannot create %s: %w", c.P.InstallDir, err)
	}

	next("Installing the Herdr tools")
	if err := in.installTools(); err != nil {
		return err
	}

	next("Installing Herdr")
	herdrVer := c.HerdrVersion()
	if o.Herdr {
		v, err := in.installHerdr()
		if err != nil {
			return err
		}
		if v != "" {
			herdrVer = v
		}
	} else {
		in.logf("    skipped (not selected)")
	}

	next("Windows Terminal")
	if o.InstallWT {
		in.installWindowsTerminal()
	} else if winos.FindWT(c.P.Env) != "" {
		in.logf("    found: %s", winos.FindWT(c.P.Env))
	} else {
		in.logf("    not installed; Herdr will open in a normal console window")
	}

	next("Fonts")
	var fonts []FontRef
	if o.Fonts {
		fonts = in.installFonts()
	} else {
		in.logf("    skipped (not selected)")
	}

	next("Your Herdr look (theme, config, terminal profile)")
	if o.Look {
		in.applyLook()
	} else {
		in.logf("    skipped (not selected)")
	}

	next("Shortcuts")
	shortcuts := in.createShortcuts(o)

	next("Agent integrations")
	in.installIntegrations(o.Integrations)

	next("Finishing")
	m := Manifest{ToolsVersion: ToolsVersion, HerdrVersion: herdrVer, InstalledAt: time.Now().Format(time.RFC3339), Shortcuts: shortcuts, Fonts: fonts, ToolsOnPath: in.toolsOnPath}
	if raw, err := json.MarshalIndent(m, "", "  "); err == nil {
		_, _ = theme.WriteIfChanged(c.P.ManifestFile(), raw)
	}
	if err := winos.SetUninstallEntry(winos.UninstallInfo{
		Name: ProductName, Version: ToolsVersion, Publisher: "Personal setup", Location: c.P.InstallDir,
		Icon: c.P.IconFile(), Command: fmt.Sprintf(`"%s" uninstall`, c.P.LaunchExe()), SizeKB: 40000,
	}); err != nil && winos.IsWindows {
		in.logf("    note: could not add the Apps & features entry (%v)", err)
	}
	winos.BroadcastEnvChange()
	in.logf("Done.")
	return nil
}

func (in *Installer) writeTool(name string) error {
	data, err := fs.ReadFile(in.Src, "tools/"+name)
	if err != nil {
		return fmt.Errorf("payload is missing %s: %w", name, err)
	}
	return in.writeFileReplacing(filepath.Join(in.C.P.InstallDir, name), data)
}

func (in *Installer) writeFileReplacing(dst string, data []byte) error {
	if cur, err := os.ReadFile(dst); err == nil && string(cur) == string(data) {
		return nil
	}
	if err := os.WriteFile(dst, data, 0o755); err == nil {
		return nil
	}
	old := dst + ".old-" + fmt.Sprint(time.Now().UnixNano())
	if err := os.Rename(dst, old); err != nil {
		return fmt.Errorf("cannot replace %s (is it running?): %w", dst, err)
	}
	return os.WriteFile(dst, data, 0o755)
}

func (in *Installer) installTools() error {
	for _, n := range []string{"herdr-launch.exe", "herdr-theme.exe"} {
		if err := in.writeTool(n); err != nil {
			return err
		}
	}
	for _, n := range []string{"herdr.ico", "herdr-appearance.ico"} {
		data, err := fs.ReadFile(in.Src, "icons/"+n)
		if err != nil {
			return err
		}
		if err := in.writeFileReplacing(filepath.Join(in.C.P.InstallDir, n), data); err != nil {
			return err
		}
	}
	for src, name := range map[string]string{
		"herdr/LICENSE":           "LICENSE-Herdr.txt",
		"fonts/FONT-LICENSES.txt": "FONT-LICENSES.txt",
		"fonts/OFL-1.1.txt":       "OFL-1.1.txt",
	} {
		data, err := fs.ReadFile(in.Src, src)
		if err != nil {
			return err
		}
		if err := in.writeFileReplacing(filepath.Join(in.C.P.InstallDir, name), data); err != nil {
			return err
		}
	}
	matches, _ := filepath.Glob(filepath.Join(in.C.P.InstallDir, "*.old-*"))
	for _, m := range matches {
		_ = os.Remove(m)
	}
	in.logf("    %s", in.C.P.InstallDir)
	added, err := winos.AddToUserPath(in.C.P.InstallDir)
	in.toolsOnPath = err == nil
	if added {
		in.logf("    added to your PATH, so herdr-theme works in new terminals")
	} else if err != nil && winos.IsWindows {
		in.logf("    note: could not update PATH (%v)", err)
	}
	return nil
}

func extractZip(data []byte, dest string) error {
	zr, err := zip.NewReader(strings.NewReader(string(data)), int64(len(data)))
	if err != nil {
		return err
	}
	root, _ := filepath.Abs(dest)
	for _, f := range zr.File {
		target := filepath.Join(root, filepath.FromSlash(f.Name))
		if target != root && !strings.HasPrefix(target, root+string(os.PathSeparator)) {
			return fmt.Errorf("unsafe path in zip: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (in *Installer) installHerdr() (string, error) {
	c := in.C
	pin, err := in.readPinned()
	if err != nil {
		return "", fmt.Errorf("payload has no Herdr package: %w", err)
	}
	if cur := c.HerdrVersion(); cur != "" && !versionLess(parseVersion(cur), parseVersion(pin.Version)) {
		in.logf("    Herdr %s is already installed (bundled: %s). Nothing to do.", cur, pin.Version)
		return cur, nil
	}
	zipData, err := fs.ReadFile(in.Src, "herdr/herdr-windows-x86_64.zip")
	if err != nil {
		return "", err
	}
	if got := sha256Hex(zipData); got != pin.SHA256 {
		return "", fmt.Errorf("bundled Herdr package is damaged (checksum %s)", got)
	}
	in.logf("    package checksum OK (%s)", pin.SHA256[:12])
	script, err := fs.ReadFile(in.Src, "herdr/install.ps1")
	if err != nil {
		return "", err
	}
	_ = os.MkdirAll(c.P.Env.Temp, 0o755)
	tmp, err := os.MkdirTemp(c.P.Env.Temp, "herdr-setup-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	zipPath := filepath.Join(tmp, "herdr-windows-x86_64.zip")
	scriptPath := filepath.Join(tmp, "install.ps1")
	if err := os.WriteFile(zipPath, zipData, 0o644); err != nil {
		return "", err
	}
	if err := os.WriteFile(scriptPath, script, 0o644); err != nil {
		return "", err
	}
	psErr := in.runOfficialInstaller(tmp, scriptPath, zipPath, pin)
	if psErr == nil && c.HerdrVersion() == "" {
		psErr = errors.New("it finished, but herdr.exe was not there afterwards")
	}
	if psErr != nil {
		in.logf("    official installer did not finish: %v", psErr)
		in.logf("    installing the package directly instead")
		if err := in.installPortable(zipData, pin.Version); err != nil {
			return "", fmt.Errorf("Herdr install failed: %w", err)
		}
	}
	ver, why := c.HerdrProbe()
	for try := 1; ver == "" && try < 5; try++ {
		time.Sleep(time.Second)
		ver, why = c.HerdrProbe()
	}
	if ver == "" {
		in.logf("    check failed: %s", why)
		return "", errors.New("Herdr was copied but herdr.exe does not start. Check antivirus or AppLocker rules")
	}
	in.logf("    herdr %s is ready: %s", ver, c.P.HerdrExe())
	return ver, nil
}

func (in *Installer) runOfficialInstaller(tmp, script, zipPath string, pin Pinned) error {
	if !winos.IsWindows {
		return errors.New("PowerShell is not available here")
	}
	ps := winos.PowerShellPath()
	if !winos.Exists(ps) {
		return errors.New("powershell.exe not found")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	var sb strings.Builder
	code, err := winos.RunHidden(ctx, tmp, &sb, ps, "-NoLogo", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-File", script, "-LocalPackagePath", zipPath, "-LocalPackageFormat", "zip",
		"-LocalPackageIdentity", pin.Version, "-LocalPackageSha256", pin.SHA256)
	for _, line := range strings.Split(strings.ReplaceAll(sb.String(), "\r", ""), "\n") {
		if t := strings.TrimSpace(line); t != "" {
			in.logf("    | %s", t)
		}
	}
	if err != nil || code != 0 {
		return fmt.Errorf("exit code %d", code)
	}
	return nil
}

func (in *Installer) installPortable(zipData []byte, version string) error {
	c := in.C
	name := version + "-x86_64-pc-windows-msvc"
	releases := c.P.ReleasesDir()
	final := filepath.Join(releases, name)
	staging := filepath.Join(releases, ".staging."+name)
	_ = os.RemoveAll(staging)
	if err := os.MkdirAll(releases, 0o755); err != nil {
		return err
	}
	if err := extractZip(zipData, staging); err != nil {
		_ = os.RemoveAll(staging)
		return err
	}
	if !winos.Exists(filepath.Join(staging, "herdr.exe")) {
		_ = os.RemoveAll(staging)
		return errors.New("package has no herdr.exe")
	}
	if winos.Exists(final) {
		_ = os.RemoveAll(final)
	}
	if err := os.Rename(staging, final); err != nil {
		return err
	}
	c.P.ExeHint = filepath.Join(final, "herdr.exe")
	if added, err := winos.AddToUserPath(final); err != nil {
		in.logf("    note: could not update PATH (%v)", err)
	} else if added {
		in.logf("    added to your PATH: %s", final)
	}
	return nil
}

func (in *Installer) installWindowsTerminal() {
	c := in.C
	if winos.FindWT(c.P.Env) != "" {
		in.logf("    already installed")
		return
	}
	winget := filepath.Join(c.P.Env.LocalAppData, "Microsoft", "WindowsApps", "winget.exe")
	if !winos.Exists(winget) {
		in.logf("    winget not found; install Windows Terminal from the Microsoft Store later")
		return
	}
	in.logf("    installing with winget (this can take a few minutes)")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	var sb strings.Builder
	code, _ := winos.RunHidden(ctx, "", &sb, winget, "install", "--id", "Microsoft.WindowsTerminal", "-e", "--silent",
		"--accept-source-agreements", "--accept-package-agreements")
	if code != 0 {
		in.logf("    winget finished with code %d; Herdr will use a normal console window until Windows Terminal is installed", code)
	} else {
		in.logf("    installed")
	}
}

func (in *Installer) installFonts() []FontRef {
	c := in.C
	var refs []FontRef
	n, failed := 0, 0
	for _, m := range FontManifest() {
		data, err := fs.ReadFile(in.Src, "fonts/"+m.File)
		if err != nil {
			in.logf("    missing in payload: %s", m.File)
			failed++
			continue
		}
		dst := filepath.Join(c.P.FontsDir, m.Install)
		if err := os.MkdirAll(c.P.FontsDir, 0o755); err != nil {
			in.logf("    cannot create fonts folder: %v", err)
			return refs
		}
		if cur, err := os.Stat(dst); err != nil || cur.Size() != int64(len(data)) {
			if err := os.WriteFile(dst, data, 0o644); err != nil {
				in.logf("    cannot write %s: %v", m.Install, err)
				failed++
				continue
			}
		}
		if _, err := winos.RegisterFont(dst, m.RegName()); err != nil && winos.IsWindows {
			in.logf("    cannot register %s: %v", m.Install, err)
			failed++
			continue
		}
		refs = append(refs, FontRef{Install: m.Install, Reg: m.RegName()})
		n++
	}
	winos.BroadcastFontChange()
	in.logf("    %d font files installed for your user account (%d problems)", n, failed)
	return refs
}

func (in *Installer) applyLook() {
	c := in.C
	if !winos.Exists(c.P.StateFile) {
		if seed, err := fs.ReadFile(in.Src, "seed/appearance.json"); err == nil {
			if _, err := theme.WriteIfChanged(c.P.StateFile, seed); err != nil {
				in.logf("    cannot save appearance: %v", err)
			} else {
				in.logf("    appearance seeded from your Linux setup")
			}
		}
	} else {
		in.logf("    keeping your existing appearance settings")
	}
	if !winos.Exists(c.P.ConfigTOML) {
		if seed, err := fs.ReadFile(in.Src, "seed/config.toml"); err == nil {
			c.SeedConfig = string(seed)
			defer func() { c.SeedConfig = "" }()
			in.logf("    creating %s from your Linux settings", c.P.ConfigTOML)
		}
	} else {
		in.logf("    kept your existing config.toml (only the theme section is managed)")
	}
	res, err := c.Apply(c.LoadState())
	if err != nil {
		in.logf("    %v", err)
		return
	}
	in.logf("    theme: %s", res.Theme.Name)
	for _, m := range res.Messages {
		in.logf("    %s", m)
	}
}

func (in *Installer) createShortcuts(o InstallOptions) []string {
	c := in.C
	var made []string
	add := func(dir, name, args, icon, desc string) {
		if dir == "" {
			in.logf("    cannot find the folder for %s", name)
			return
		}
		lnk := filepath.Join(dir, name+".lnk")
		if err := winos.CreateShortcut(lnk, c.P.LaunchExe(), args, c.P.Env.UserProfile, icon, 0, desc); err != nil {
			if winos.IsWindows {
				in.logf("    cannot create %s: %v", lnk, err)
			}
			return
		}
		made = append(made, lnk)
		in.logf("    %s", lnk)
	}
	if o.StartMenu {
		prog := winos.KnownFolder("Programs")
		add(prog, "Herdr", "launch", c.P.IconFile(), "Open Herdr in its own window")
		add(prog, "Herdr Appearance", "appearance", c.P.AppIconFile(), "Pick the Herdr theme and font")
	}
	if o.Desktop {
		add(winos.KnownFolder("Desktop"), "Herdr", "launch", c.P.IconFile(), "Open Herdr in its own window")
	}
	if len(made) == 0 {
		in.logf("    none created")
	}
	return made
}

func (in *Installer) installIntegrations(ids []string) {
	c := in.C
	exe := c.P.HerdrExe()
	if len(ids) == 0 {
		in.logf("    none selected")
		return
	}
	if exe == "" {
		in.logf("    herdr.exe not found; skipped")
		return
	}
	for _, id := range ids {
		if _, ok := agentDirs[id]; !ok {
			continue
		}
		out, code, err := c.runTimeout(60*time.Second, exe, "integration", "install", id)
		line := strings.TrimSpace(strings.SplitN(strings.TrimSpace(out), "\n", 2)[0])
		if err != nil || code != 0 {
			in.logf("    %s: not installed (%s)", id, line)
			continue
		}
		in.logf("    %s: %s", id, line)
	}
}

type UninstallResult struct{ Lines []string }

func (c *Ctx) Uninstall(log func(string)) error {
	say := func(f string, a ...any) { log(fmt.Sprintf(f, a...)) }
	var m Manifest
	if raw, err := os.ReadFile(c.P.ManifestFile()); err == nil {
		_ = json.Unmarshal(raw, &m)
	}
	for _, s := range m.Shortcuts {
		if os.Remove(s) == nil {
			say("removed shortcut %s", s)
		}
	}
	if err := os.Remove(c.P.FragmentFile()); err == nil || os.IsNotExist(err) {
		_ = os.Remove(c.P.FragmentDir)
		say("removed Windows Terminal profile")
		now := time.Now()
		for _, f := range c.P.WTSettingsFiles() {
			_ = os.Chtimes(f, now, now)
		}
	}
	for _, f := range m.Fonts {
		winos.RemoveFont(c.P.FontsDir, f.Install, f.Reg)
	}
	if len(m.Fonts) > 0 {
		winos.BroadcastFontChange()
		say("removed %d font files (Windows may keep them until the next restart)", len(m.Fonts))
	}
	if m.ToolsOnPath {
		if removed, _ := winos.RemoveFromUserPath(c.P.InstallDir); removed {
			say("removed %s from your PATH", c.P.InstallDir)
		}
	}
	winos.DeleteUninstallEntry()
	say("removed the Apps & features entry")
	if err := winos.ScheduleSelfDelete(c.P.InstallDir); err != nil && winos.IsWindows {
		say("could not schedule removal of %s: %v", c.P.InstallDir, err)
	} else if !winos.IsWindows {
		_ = os.RemoveAll(c.P.InstallDir)
	}
	say("Herdr itself and your %s stay in place.", c.P.CfgDir)
	return nil
}
