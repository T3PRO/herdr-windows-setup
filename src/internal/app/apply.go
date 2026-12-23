package app

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"herdrwin/internal/theme"
	"herdrwin/internal/winos"
)

type Runner func(ctx context.Context, dir string, name string, args ...string) (string, int, error)

type Ctx struct {
	P     Paths
	Cat   theme.Catalog
	Run   Runner
	Light func() bool
	Log   func(string)

	SeedConfig string
}

func NewCtx() *Ctx {
	p := NewPaths(winos.CurrentEnv())
	return &Ctx{
		P:     p,
		Cat:   theme.NewCatalog(p.UserThemes),
		Run:   defaultRunner,
		Light: winos.PrefersLight,
		Log:   func(string) {},
	}
}

func defaultRunner(ctx context.Context, dir string, name string, args ...string) (string, int, error) {
	var sb strings.Builder
	code, err := winos.RunHidden(ctx, dir, &sb, name, args...)
	return sb.String(), code, err
}

type Result struct {
	Theme    theme.Theme       `json:"theme"`
	State    theme.State       `json:"state"`
	Base     string            `json:"base"`
	Tokens   map[string]string `json:"tokens"`
	Preview  map[string]string `json:"preview"`
	Colours  theme.Colours     `json:"colours"`
	Messages []string          `json:"messages"`
}

func (c *Ctx) runTimeout(d time.Duration, name string, args ...string) (string, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	return c.Run(ctx, "", name, args...)
}

func (c *Ctx) configOK(herdr string) (bool, string) {
	if herdr == "" {
		return true, ""
	}
	out, code, err := c.runTimeout(10*time.Second, herdr, "config", "check")
	if err != nil && code < 0 {
		return true, err.Error()
	}
	return code == 0, strings.TrimSpace(out)
}

func (c *Ctx) ApplyHerdrConfig(t theme.Theme, s theme.State) string {
	herdr := c.P.HerdrExe()
	oldBytes, err := os.ReadFile(c.P.ConfigTOML)
	fresh := false
	if os.IsNotExist(err) {
		oldBytes, err, fresh = []byte(c.SeedConfig), nil, c.SeedConfig != ""
	}
	if err != nil {
		return "herdr: cannot read config (" + err.Error() + ")"
	}
	old := string(oldBytes)
	next := theme.ReplaceThemeSection(old, theme.HerdrBlock(t, s))
	if old == "" {
		next = strings.TrimLeft(next, "\r\n")
	}
	if s.NativeCursor {
		next = theme.SetKey(next, "ui", "host_cursor", `"native"`, false)
	} else if strings.Contains(next, "host_cursor = \"native\"") {
		next = theme.SetKey(next, "ui", "host_cursor", "", true)
	}
	if next == old && !fresh {
		return "herdr: unchanged"
	}
	if old != "" && !fresh {
		backup := c.P.ConfigTOML + ".before-herdr-setup"
		if !winos.Exists(backup) {
			_ = os.WriteFile(backup, oldBytes, 0o644)
		}
	}
	wasOK, _ := c.configOK(herdr)
	if _, err := theme.WriteIfChanged(c.P.ConfigTOML, []byte(next)); err != nil {
		return "herdr: cannot write config (" + err.Error() + ")"
	}
	ok, msg := c.configOK(herdr)
	if wasOK && !ok {
		_, _ = theme.WriteIfChanged(c.P.ConfigTOML, oldBytes)
		return "herdr: config check failed, kept old config (" + msg + ")"
	}
	if herdr == "" {
		return "herdr: saved (herdr.exe not found yet)"
	}
	if _, code, _ := c.runTimeout(10*time.Second, herdr, "server", "reload-config"); code == 0 {
		return "herdr: reloaded"
	}
	return "herdr: saved (server not running)"
}

func (c *Ctx) ApplyTerminal(t theme.Theme, s theme.State) string {
	herdr := c.P.HerdrExe()
	if herdr == "" {
		herdr = "herdr.exe"
	}
	icon := ""
	if winos.Exists(c.P.IconFile()) {
		icon = c.P.IconFile()
	}
	frag := theme.BuildFragment(t, s, theme.WTOptions{
		AppName: FragmentApp, ProfileName: ProfileName, HerdrExe: herdr, IconPath: icon, StartDir: "%USERPROFILE%",
	})
	changed, err := theme.WriteIfChanged(c.P.FragmentFile(), theme.MarshalFragment(frag))
	if err != nil {
		return "terminal: cannot write profile (" + err.Error() + ")"
	}
	if !changed {
		return "terminal: unchanged"
	}
	now := time.Now()
	touched := 0
	for _, f := range c.P.WTSettingsFiles() {
		if os.Chtimes(f, now, now) == nil {
			touched++
		}
	}
	if touched > 0 {
		return "terminal: profile updated, Windows Terminal asked to reload"
	}
	return "terminal: profile updated (shows in new Windows Terminal windows)"
}

func (c *Ctx) Apply(s theme.State) (Result, error) {
	s.Normalize(c.Cat)
	t := s.Resolve(c.Cat, c.Light())
	if _, err := theme.SaveState(c.P.StateFile, s); err != nil {
		return Result{}, fmt.Errorf("cannot save appearance: %w", err)
	}
	base, tokens := theme.HerdrTokens(t, s)
	res := Result{Theme: t, State: s, Base: base, Tokens: tokens, Preview: theme.PreviewTokens(t, s), Colours: theme.Resolve(t, s)}
	res.Messages = []string{c.ApplyTerminal(t, s), c.ApplyHerdrConfig(t, s)}
	return res, nil
}

func (c *Ctx) LoadState() theme.State {
	s, err := theme.LoadState(c.P.StateFile)
	if err != nil {
		c.Log(err.Error())
	}
	s.Normalize(c.Cat)
	return s
}
