package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"herdrwin/internal/theme"
	"herdrwin/internal/winos"
)

func stagedPayload(t *testing.T) fs.FS {
	t.Helper()
	proj, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	if !winos.Exists(filepath.Join(proj, "payload", "herdr", "pinned.json")) {
		t.Skip("payload folder not present")
	}
	root := t.TempDir()
	link := func(rel, from string) {
		dst := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(from, dst); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range []string{"herdr-windows-x86_64.zip", "install.ps1", "pinned.json", "LICENSE"} {
		link("herdr/"+n, filepath.Join(proj, "payload", "herdr", n))
	}
	ents, _ := os.ReadDir(filepath.Join(proj, "payload", "fonts"))
	for _, e := range ents {
		link("fonts/"+e.Name(), filepath.Join(proj, "payload", "fonts", e.Name()))
	}
	for _, n := range []string{"herdr.ico", "herdr-appearance.ico"} {
		link("icons/"+n, filepath.Join(proj, "payload", "icons", n))
	}
	for _, n := range []string{"appearance.json", "config.toml"} {
		link("seed/"+n, filepath.Join(proj, "payload", "seed", n))
	}
	for _, n := range []string{"herdr-launch.exe", "herdr-theme.exe"} {
		if err := os.MkdirAll(filepath.Join(root, "tools"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "tools", n), []byte("MZ stub "+n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return os.DirFS(root)
}

func fakeHerdr(version string) Runner {
	return func(_ context.Context, _ string, name string, args ...string) (string, int, error) {
		if len(args) > 0 && args[0] == "--version" {
			return "herdr " + version + "\n", 0, nil
		}
		return "", 0, nil
	}
}

func TestFullInstallInSandbox(t *testing.T) {
	src := stagedPayload(t)
	c, _ := sandbox(t, false)
	c.Run = fakeHerdr("0.9.5")
	var log []string
	in := &Installer{C: c, Src: src, Log: func(s string) { log = append(log, s) }}
	opts := c.DefaultOptions()
	opts.Integrations = nil
	if err := in.Run(opts); err != nil {
		t.Fatalf("install failed: %v\n%s", err, strings.Join(log, "\n"))
	}
	all := strings.Join(log, "\n")
	for _, want := range []string{"[1/8]", "[8/8]", "package checksum OK", "installing the package directly instead", "Done."} {
		if !strings.Contains(all, want) {
			t.Errorf("log lacks %q:\n%s", want, all)
		}
	}
	for _, f := range []string{c.P.LaunchExe(), c.P.ThemeExe(), c.P.IconFile(), c.P.AppIconFile(), c.P.ConfigTOML, c.P.StateFile, c.P.FragmentFile(), c.P.ManifestFile()} {
		if !winos.Exists(f) {
			t.Errorf("missing %s", f)
		}
	}
	rel := filepath.Join(c.P.ReleasesDir(), "0.9.5-x86_64-pc-windows-msvc")
	for _, f := range []string{"herdr.exe", "conpty/conpty.dll", "conpty/x64/OpenConsole.exe", "conpty/arm64/OpenConsole.exe", "conpty/herdr-conpty.json",
		"THIRD-PARTY-NOTICES/Microsoft.Windows.Console.ConPTY-LICENSE.txt"} {
		if !winos.Exists(filepath.Join(rel, filepath.FromSlash(f))) {
			t.Errorf("release lacks %s", f)
		}
	}
	for _, m := range FontManifest() {
		if !winos.Exists(filepath.Join(c.P.FontsDir, m.Install)) {
			t.Errorf("font not installed: %s", m.Install)
		}
	}
	cfg, _ := os.ReadFile(c.P.ConfigTOML)
	for _, want := range []string{"onboarding = false", `window_title = "▲ HERDR // {workspace}"`, `delivery = "system"`, "[theme.custom]", `accent = "#38e6ff"`} {
		if !strings.Contains(string(cfg), want) {
			t.Errorf("config lacks %q:\n%s", want, cfg)
		}
	}
	if strings.Contains(string(cfg), "terminal") {
		t.Errorf("config still has the Linux toast setting:\n%s", cfg)
	}
	st, err := theme.LoadState(c.P.StateFile)
	if err != nil || st.Theme != "arc" || st.Font != "Source Code Pro" || st.Size != 10 {
		t.Errorf("state not seeded from the Linux setup: %+v %v", st, err)
	}
	var m Manifest
	raw, _ := os.ReadFile(c.P.ManifestFile())
	if err := json.Unmarshal(raw, &m); err != nil || m.HerdrVersion != "0.9.5" {
		t.Errorf("manifest: %+v %v", m, err)
	}
	if winos.Exists(c.P.ConfigTOML + ".before-herdr-setup") {
		t.Errorf("fresh install left a pointless config backup")
	}
	before, _ := os.ReadFile(c.P.ConfigTOML)
	if err := in.Run(opts); err != nil {
		t.Fatalf("second run failed: %v", err)
	}
	after, _ := os.ReadFile(c.P.ConfigTOML)
	if string(before) != string(after) {
		t.Errorf("second run changed the config")
	}
}

func TestInstallSkipsWhenNewerHerdrExists(t *testing.T) {
	src := stagedPayload(t)
	c, _ := sandbox(t, true)
	c.Run = fakeHerdr("0.9.9")
	var log []string
	in := &Installer{C: c, Src: src, Log: func(s string) { log = append(log, s) }}
	opts := c.DefaultOptions()
	opts.Integrations = nil
	if err := in.Run(opts); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(log, "\n"), "already installed") {
		t.Errorf("did not skip:\n%s", strings.Join(log, "\n"))
	}
	if winos.Exists(c.P.ReleasesDir()) {
		t.Errorf("a release was extracted although a newer Herdr exists")
	}
}

func TestInstallRejectsDamagedPackage(t *testing.T) {
	src := stagedPayload(t)
	c, _ := sandbox(t, false)
	c.Run = fakeHerdr("0.9.5")
	bad := t.TempDir()
	for _, rel := range []string{"herdr/pinned.json", "herdr/install.ps1", "herdr/herdr-windows-x86_64.zip", "herdr/LICENSE", "fonts/FONT-LICENSES.txt", "fonts/OFL-1.1.txt", "icons/herdr.ico", "icons/herdr-appearance.ico", "tools/herdr-launch.exe", "tools/herdr-theme.exe"} {
		data, err := fs.ReadFile(src, rel)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(rel, ".zip") {
			data = append(data[:len(data)-8:len(data)-8], []byte("tampered")...)
		}
		dst := filepath.Join(bad, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(dst), 0o755)
		_ = os.WriteFile(dst, data, 0o644)
	}
	in := &Installer{C: c, Src: os.DirFS(bad)}
	opts := InstallOptions{Herdr: true}
	err := in.Run(opts)
	if err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Fatalf("expected damaged-package error, got %v", err)
	}
}

func TestExtractZipBlocksPathTraversal(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("../evil.txt")
	_, _ = w.Write([]byte("x"))
	_ = zw.Close()
	dest := filepath.Join(t.TempDir(), "out")
	if err := extractZip(buf.Bytes(), dest); err == nil {
		t.Fatal("zip-slip was not blocked")
	}
	if winos.Exists(filepath.Join(filepath.Dir(dest), "evil.txt")) {
		t.Fatal("file escaped the destination")
	}
}

func TestVersionCompare(t *testing.T) {
	cases := []struct {
		a, b string
		less bool
	}{{"0.9.4", "0.9.5", true}, {"0.9.5", "0.9.5", false}, {"0.10.0", "0.9.5", false}, {"herdr 0.9.1", "0.9.5", true}, {"1.0.0", "0.9.9", false}}
	for _, c := range cases {
		if got := versionLess(parseVersion(c.a), parseVersion(c.b)); got != c.less {
			t.Errorf("%s < %s = %v", c.a, c.b, got)
		}
	}
}

func TestUninstallRemovesWhatSetupAdded(t *testing.T) {
	src := stagedPayload(t)
	c, _ := sandbox(t, false)
	c.Run = fakeHerdr("0.9.5")
	in := &Installer{C: c, Src: src}
	opts := c.DefaultOptions()
	opts.Integrations = nil
	if err := in.Run(opts); err != nil {
		t.Fatal(err)
	}
	if err := c.Uninstall(func(string) {}); err != nil {
		t.Fatal(err)
	}
	if winos.Exists(c.P.FragmentDir) || winos.Exists(c.P.InstallDir) {
		t.Errorf("setup files remain")
	}
	if !winos.Exists(c.P.ConfigTOML) || c.P.HerdrExe() == "" {
		t.Errorf("uninstall removed herdr or its config")
	}
}
