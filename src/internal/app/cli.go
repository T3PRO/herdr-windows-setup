package app

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"herdrwin/internal/theme"
	"herdrwin/internal/winos"
)

const CLIUsage = `herdr-theme: pick, fine-tune and apply the Herdr look on Windows

Usage:
  herdr-theme list                 list themes
  herdr-theme set <id|auto> [dark=<id>] [light=<id>]
                                   switch theme (auto = follow Windows light/dark at launch)
  herdr-theme tune key=value ...   font="Fira Code" size=11 line=1.1 opacity=95 accent=#ff8800
                                   accent=default bold=on native_cursor=on cursor=underline blink=on
  herdr-theme show                 print the current settings
  herdr-theme apply                apply the saved settings again
  herdr-theme reset                go back to the original Tokyo Night look
  herdr-theme status               check what is installed and where
  herdr-theme version

Custom themes: put JSON files in %APPDATA%\herdr\themes with the keys
  id, name, mode ("dark"|"light"), bg, fg, accent, palette (16 hex colours)
  optional: cursor, sel, title, button, base (a built-in herdr theme)
`

func RunCLI(c *Ctx, args []string, out io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(out, CLIUsage)
		return 0
	}
	cmd, rest := args[0], args[1:]
	st := c.LoadState()
	switch cmd {
	case "help", "-h", "--help", "/?":
		fmt.Fprint(out, CLIUsage)
		return 0
	case "version", "--version", "-V":
		fmt.Fprintf(out, "herdr-theme %s (Herdr setup tools for Windows)\n", ToolsVersion)
		return 0
	case "list":
		for _, t := range c.Cat.All() {
			mark := " "
			if t.ID == st.Theme {
				mark = "*"
			}
			fmt.Fprintf(out, "%s %-18s %-20s %-5s %s\n", mark, t.ID, t.Name, t.Mode, t.Group)
		}
		mark := " "
		if st.Theme == "auto" {
			mark = "*"
		}
		fmt.Fprintf(out, "%s auto               follows Windows: dark=%s light=%s\n", mark, st.AutoDark, st.AutoLight)
		return 0
	case "show":
		raw, _ := json.MarshalIndent(st, "", "  ")
		fmt.Fprintln(out, string(raw))
		fmt.Fprintln(out, "active theme:", st.Resolve(c.Cat, c.Light()).ID)
		return 0
	case "status":
		return c.status(out)
	case "reset":
		st = theme.DefaultState()
	case "set":
		if len(rest) < 1 {
			fmt.Fprintln(out, "usage: herdr-theme set <id|auto> [dark=<id>] [light=<id>]")
			return 2
		}
		id := rest[0]
		if id != "auto" && !c.Cat.Has(id) {
			fmt.Fprintf(out, "unknown theme %s; see: herdr-theme list\n", id)
			return 2
		}
		st.Theme = id
		for _, a := range rest[1:] {
			k, v, _ := strings.Cut(a, "=")
			if (k == "dark" || k == "light") && c.Cat.Has(v) {
				if k == "dark" {
					st.AutoDark = v
				} else {
					st.AutoLight = v
				}
			}
		}
	case "tune":
		if err := st.Tune(rest); err != nil {
			fmt.Fprintln(out, err)
			return 2
		}
	case "apply":
	default:
		fmt.Fprint(out, CLIUsage)
		return 2
	}
	res, err := c.Apply(st)
	if err != nil {
		fmt.Fprintln(out, err)
		return 1
	}
	verbose := cmd != "apply"
	for _, a := range rest {
		if a == "-v" {
			verbose = true
		}
	}
	if verbose {
		fmt.Fprintf(out, "theme: %s (%s)\n", res.Theme.Name, res.Theme.ID)
		for _, m := range res.Messages {
			fmt.Fprintln(out, " ", m)
		}
	}
	return 0
}

func yesno(ok bool) string {
	if ok {
		return "yes"
	}
	return "NO"
}

func (c *Ctx) status(out io.Writer) int {
	p := c.P
	herdr := p.HerdrExe()
	fmt.Fprintf(out, "Herdr program        %s\n", orNone(herdr))
	if herdr != "" {
		fmt.Fprintf(out, "Herdr version        %s\n", orNone(c.HerdrVersion()))
	}
	fmt.Fprintf(out, "Windows Terminal     %s\n", orNone(winos.FindWT(p.Env)))
	b, kind := winos.FindBrowser(p.Env)
	fmt.Fprintf(out, "Window for pickers   %s %s\n", kind, b)
	fmt.Fprintf(out, "Config file          %s (exists: %s)\n", p.ConfigTOML, yesno(winos.Exists(p.ConfigTOML)))
	fmt.Fprintf(out, "Appearance file      %s (exists: %s)\n", p.StateFile, yesno(winos.Exists(p.StateFile)))
	fmt.Fprintf(out, "Terminal profile     %s (exists: %s)\n", p.FragmentFile(), yesno(winos.Exists(p.FragmentFile())))
	have, total := 0, 0
	for _, m := range FontManifest() {
		total++
		if winos.Exists(filepath.Join(p.FontsDir, m.Install)) {
			have++
		}
	}
	fmt.Fprintf(out, "Fonts installed      %d of %d files in %s\n", have, total, p.FontsDir)
	fmt.Fprintf(out, "Setup tools          %s (exists: %s)\n", p.InstallDir, yesno(winos.Exists(p.LaunchExe())))
	fmt.Fprintf(out, "Windows light mode   %s\n", yesno(c.Light()))
	st := c.LoadState()
	fmt.Fprintf(out, "Theme                %s, font %s %d\n", st.Theme, st.Font, st.Size)
	_ = time.Now
	_ = os.Stdout
	return 0
}

func orNone(s string) string {
	if s == "" {
		return "not found"
	}
	return s
}
