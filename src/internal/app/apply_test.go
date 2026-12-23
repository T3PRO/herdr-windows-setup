package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"herdrwin/internal/theme"
	"herdrwin/internal/winos"
)

type call struct {
	name string
	args []string
}

func sandbox(t *testing.T, withHerdr bool) (*Ctx, *[]call) {
	t.Helper()
	root := t.TempDir()
	e := winos.Env{
		AppData: filepath.Join(root, "Roaming"), LocalAppData: filepath.Join(root, "Local"),
		UserProfile: filepath.Join(root, "User"), Temp: filepath.Join(root, "Temp"),
	}
	t.Setenv("HERDR_HOME", "")
	p := NewPaths(e)
	if withHerdr {
		exe := filepath.Join(e.LocalAppData, "Programs", "Herdr", "bin", "herdr.exe")
		if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(exe, []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	calls := &[]call{}
	c := &Ctx{
		P: p, Cat: theme.NewCatalog(p.UserThemes), Light: func() bool { return false }, Log: func(string) {},
		Run: func(_ context.Context, _ string, name string, args ...string) (string, int, error) {
			*calls = append(*calls, call{name, args})
			return "", 0, nil
		},
	}
	return c, calls
}

func arcState() theme.State {
	s := theme.DefaultState()
	s.Theme = "arc"
	s.Font = "Source Code Pro"
	s.Size = 10
	return s
}

func TestApplyFreshInstall(t *testing.T) {
	c, calls := sandbox(t, true)
	res, err := c.Apply(arcState())
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := os.ReadFile(c.P.ConfigTOML)
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(string(cfg), "\n") {
		t.Fatalf("config starts with blank line: %q", cfg)
	}
	for _, want := range []string{"[theme]", `name = "catppuccin"`, "[theme.custom]", `accent = "#38e6ff"`, "# managed by herdr-theme (theme: arc)"} {
		if !strings.Contains(string(cfg), want) {
			t.Errorf("config lacks %q:\n%s", want, cfg)
		}
	}
	raw, err := os.ReadFile(c.P.FragmentFile())
	if err != nil {
		t.Fatal(err)
	}
	var frag theme.WTFragment
	if err := json.Unmarshal(raw, &frag); err != nil {
		t.Fatal(err)
	}
	p := frag.Profiles[0]
	if p.Name != "Herdr" || p.Font.Face != "Source Code Pro" || p.Font.Size != 10 || p.ColorScheme != "Herdr - Arc Reactor" {
		t.Errorf("profile wrong: %+v", p)
	}
	if !strings.HasSuffix(p.Commandline, "herdr.exe") {
		t.Errorf("commandline %q", p.Commandline)
	}
	if frag.Schemes[0].Background != "#02060b" || frag.Schemes[0].Red != "#ff5c7a" {
		t.Errorf("scheme wrong: %+v", frag.Schemes[0])
	}
	if res.Base != "catppuccin" || res.Tokens["accent"] != "#38e6ff" {
		t.Errorf("result tokens wrong: %s %v", res.Base, res.Tokens)
	}
	var sawCheck, sawReload bool
	for _, cl := range *calls {
		if len(cl.args) >= 2 && cl.args[0] == "config" && cl.args[1] == "check" {
			sawCheck = true
		}
		if len(cl.args) >= 2 && cl.args[0] == "server" && cl.args[1] == "reload-config" {
			sawReload = true
		}
	}
	if !sawCheck || !sawReload {
		t.Errorf("expected config check and reload, got %v", *calls)
	}
}

func TestApplyKeepsExistingConfigAndBacksUp(t *testing.T) {
	c, _ := sandbox(t, true)
	orig := "onboarding = false\n\n[theme]\nname = \"nord\"\n\n[ui]\nwindow_title = \"mine\"\n\n[keys]\nprefix = \"ctrl+a\"\n"
	if err := os.MkdirAll(c.P.CfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c.P.ConfigTOML, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Apply(arcState()); err != nil {
		t.Fatal(err)
	}
	cfg, _ := os.ReadFile(c.P.ConfigTOML)
	for _, keep := range []string{`window_title = "mine"`, `prefix = "ctrl+a"`, "onboarding = false"} {
		if !strings.Contains(string(cfg), keep) {
			t.Errorf("lost %q:\n%s", keep, cfg)
		}
	}
	if strings.Contains(string(cfg), `name = "nord"`) {
		t.Errorf("old theme not replaced:\n%s", cfg)
	}
	bak, err := os.ReadFile(c.P.ConfigTOML + ".before-herdr-setup")
	if err != nil || string(bak) != orig {
		t.Errorf("backup missing or different: %v %q", err, bak)
	}
}

func TestApplyIsIdempotent(t *testing.T) {
	c, _ := sandbox(t, true)
	if _, err := c.Apply(arcState()); err != nil {
		t.Fatal(err)
	}
	res, err := c.Apply(arcState())
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range res.Messages {
		if !strings.HasSuffix(m, "unchanged") {
			t.Errorf("second apply changed something: %q", m)
		}
	}
}

func TestApplyRevertsConfigThatFailsCheck(t *testing.T) {
	c, _ := sandbox(t, true)
	orig := "onboarding = false\n"
	_ = os.MkdirAll(c.P.CfgDir, 0o755)
	_ = os.WriteFile(c.P.ConfigTOML, []byte(orig), 0o644)
	n := 0
	c.Run = func(_ context.Context, _ string, name string, args ...string) (string, int, error) {
		if len(args) >= 2 && args[0] == "config" && args[1] == "check" {
			n++
			if n == 2 {
				return "bad key", 1, nil
			}
		}
		return "", 0, nil
	}
	res, err := c.Apply(arcState())
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ := os.ReadFile(c.P.ConfigTOML)
	if string(cfg) != orig {
		t.Errorf("config not reverted: %q", cfg)
	}
	if !strings.Contains(strings.Join(res.Messages, "|"), "config check failed") {
		t.Errorf("no failure message: %v", res.Messages)
	}
}

func TestNativeCursorToggle(t *testing.T) {
	c, _ := sandbox(t, true)
	s := arcState()
	s.NativeCursor = true
	if _, err := c.Apply(s); err != nil {
		t.Fatal(err)
	}
	cfg, _ := os.ReadFile(c.P.ConfigTOML)
	if !strings.Contains(string(cfg), "[ui]\nhost_cursor = \"native\"") {
		t.Errorf("host_cursor missing:\n%s", cfg)
	}
	s.NativeCursor = false
	if _, err := c.Apply(s); err != nil {
		t.Fatal(err)
	}
	cfg, _ = os.ReadFile(c.P.ConfigTOML)
	if strings.Contains(string(cfg), "host_cursor") {
		t.Errorf("host_cursor not removed:\n%s", cfg)
	}
}

func TestApplyWithoutHerdrStillWritesFiles(t *testing.T) {
	c, calls := sandbox(t, false)
	res, err := c.Apply(arcState())
	if err != nil {
		t.Fatal(err)
	}
	if !winos.Exists(c.P.ConfigTOML) || !winos.Exists(c.P.FragmentFile()) {
		t.Fatal("files missing")
	}
	if len(*calls) != 0 {
		t.Errorf("should not run herdr when missing: %v", *calls)
	}
	if !strings.Contains(res.Messages[1], "not found") {
		t.Errorf("message: %v", res.Messages)
	}
}

func TestAutoThemeFollowsLightSetting(t *testing.T) {
	c, _ := sandbox(t, true)
	s := arcState()
	s.Theme = "auto"
	c.Light = func() bool { return true }
	res, _ := c.Apply(s)
	if res.Theme.ID != s.AutoLight && res.Theme.ID != "white" {
		t.Errorf("light theme: %s", res.Theme.ID)
	}
	c.Light = func() bool { return false }
	res, _ = c.Apply(s)
	if res.Theme.Mode != "dark" {
		t.Errorf("dark theme: %s", res.Theme.ID)
	}
}

func TestWriteSampleFragments(t *testing.T) {
	dir := os.Getenv("WRITE_FRAGMENTS")
	if dir == "" {
		t.Skip("set WRITE_FRAGMENTS to a folder to export one fragment per theme")
	}
	c, _ := sandbox(t, true)
	for _, th := range theme.Builtin() {
		s := arcState()
		s.Theme = th.ID
		s.Line = 1.1
		s.Opacity = 90
		s.Cursor = "underline"
		s.BrightBold = true
		if _, err := c.Apply(s); err != nil {
			t.Fatal(err)
		}
		raw, _ := os.ReadFile(c.P.FragmentFile())
		if err := os.WriteFile(filepath.Join(dir, th.ID+".json"), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func waitMs(n int) { time.Sleep(time.Duration(n) * time.Millisecond) }
