package theme

import (
	"fmt"
	"regexp"
	"strings"
)

const managedMarker = "# managed by herdr-theme"

type kv struct{ K, V string }

func tokens(t Theme, s State) (string, []kv) {
	c := Resolve(t, s)
	bg, fg, acc, pal := c.BG, c.FG, c.Accent, c.Palette
	light := t.Mode == "light"
	over := s.Accent != nil && *s.Accent != ""
	if t.Base != "" {
		out := []kv{{"panel_bg", "reset"}}
		if over {
			out = append(out, kv{"accent", acc}, kv{"active_row_bg", Mix(bg, acc, 0.16)}, kv{"selection_bg", Mix(bg, acc, 0.30)})
		}
		return t.Base, out
	}
	base := "catppuccin"
	sideTarget, sideAmt := acc, 0.035
	if light {
		base = "catppuccin-latte"
		sideTarget, sideAmt = fg, 0.05
	}
	return base, []kv{
		{"accent", acc}, {"panel_bg", "reset"}, {"text", fg},
		{"sidebar_bg", Mix(bg, sideTarget, sideAmt)},
		{"active_row_bg", Mix(bg, acc, 0.16)}, {"selection_bg", Mix(bg, acc, 0.30)},
		{"surface_dim", Mix(bg, fg, 0.06)}, {"surface0", Mix(bg, fg, 0.12)}, {"surface1", Mix(bg, fg, 0.20)},
		{"overlay0", Mix(bg, fg, 0.40)}, {"overlay1", Mix(bg, fg, 0.50)}, {"subtext0", Mix(bg, fg, 0.75)},
		{"red", pal[1]}, {"green", pal[2]}, {"yellow", pal[3]}, {"blue", pal[4]}, {"mauve", pal[5]},
		{"peach", Mix(pal[1], pal[3], 0.5)},
	}
}

func HerdrTokens(t Theme, s State) (string, map[string]string) {
	base, list := tokens(t, s)
	m := map[string]string{}
	for _, e := range list {
		m[e.K] = e.V
	}
	return base, m
}

func PreviewTokens(t Theme, s State) map[string]string {
	c := Resolve(t, s)
	bg, fg, acc, pal := c.BG, c.FG, c.Accent, c.Palette
	light := t.Mode == "light"
	sideTarget, sideAmt := acc, 0.035
	if light {
		sideTarget, sideAmt = fg, 0.05
	}
	m := map[string]string{
		"accent": acc, "panel_bg": bg, "text": fg,
		"sidebar_bg":    Mix(bg, sideTarget, sideAmt),
		"active_row_bg": Mix(bg, acc, 0.16), "selection_bg": c.Sel,
		"surface_dim": Mix(bg, fg, 0.06), "surface0": Mix(bg, fg, 0.12), "surface1": Mix(bg, fg, 0.20),
		"overlay0": Mix(bg, fg, 0.40), "overlay1": Mix(bg, fg, 0.50), "subtext0": Mix(bg, fg, 0.75),
		"red": pal[1], "green": pal[2], "yellow": pal[3], "blue": pal[4], "mauve": pal[5],
		"peach": Mix(pal[1], pal[3], 0.5),
	}
	_, real := HerdrTokens(t, s)
	for k, v := range real {
		if v != "reset" {
			m[k] = v
		}
	}
	return m
}

func HerdrBlock(t Theme, s State) string {
	base, list := tokens(t, s)
	var b strings.Builder
	b.WriteString("[theme]\n")
	fmt.Fprintf(&b, "name = %q\n", base)
	b.WriteString("auto_switch = false\n\n")
	fmt.Fprintf(&b, "%s (theme: %s)\n", managedMarker, t.ID)
	b.WriteString("[theme.custom]\n")
	for _, e := range list {
		fmt.Fprintf(&b, "%s = %q\n", e.K, e.V)
	}
	return b.String()
}

func splitLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	if text == "" {
		return nil
	}
	text = strings.TrimSuffix(text, "\n")
	return strings.Split(text, "\n")
}

func DetectEOL(text string) string {
	if strings.Contains(text, "\r\n") {
		return "\r\n"
	}
	return "\n"
}

func joinLines(lines []string, eol string) string {
	out := strings.Join(lines, "\n")
	out = strings.TrimRight(out, "\n") + "\n"
	if eol == "\r\n" {
		out = strings.ReplaceAll(out, "\n", "\r\n")
	}
	return out
}

func ReplaceThemeSection(text, block string) string {
	eol := DetectEOL(text)
	var out []string
	inserted, skipping := false, false
	blockLines := strings.Split(strings.TrimRight(block, "\n"), "\n")
	for _, line := range splitLines(text) {
		s := strings.TrimSpace(line)
		if strings.HasPrefix(s, "[") {
			name := strings.TrimSpace(strings.Trim(s, "[]"))
			if name == "theme" || strings.HasPrefix(name, "theme.") {
				skipping = true
				if n := len(out); n > 0 && strings.HasPrefix(out[n-1], managedMarker) {
					out = out[:n-1]
				}
				if !inserted {
					for len(out) > 0 && out[len(out)-1] == "" {
						out = out[:len(out)-1]
					}
					if len(out) > 0 {
						out = append(out, "")
					}
					out = append(out, blockLines...)
					out = append(out, "")
					inserted = true
				}
				continue
			}
			skipping = false
		}
		if skipping {
			continue
		}
		out = append(out, line)
	}
	if !inserted {
		for len(out) > 0 && out[len(out)-1] == "" {
			out = out[:len(out)-1]
		}
		out = append(out, "")
		out = append(out, blockLines...)
	}
	return joinLines(out, eol)
}

func SetKey(text, section, key, value string, remove bool) string {
	eol := DetectEOL(text)
	lines := splitLines(text)
	header := "[" + section + "]"
	keyRe := regexp.MustCompile(`^\s*` + regexp.QuoteMeta(key) + `\s*=`)
	start := -1
	for i, l := range lines {
		if strings.TrimSpace(l) == header {
			start = i
			break
		}
	}
	entry := fmt.Sprintf("%s = %s", key, value)
	if start < 0 {
		if remove {
			return joinLines(lines, eol)
		}
		for len(lines) > 0 && lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, header, entry)
		return joinLines(lines, eol)
	}
	end := len(lines)
	for i := start + 1; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "[") {
			end = i
			break
		}
	}
	for i := start + 1; i < end; i++ {
		if keyRe.MatchString(lines[i]) {
			if remove {
				lines = append(lines[:i], lines[i+1:]...)
			} else {
				lines[i] = entry
			}
			return joinLines(lines, eol)
		}
	}
	if remove {
		return joinLines(lines, eol)
	}
	insertAt := start + 1
	for i := start + 1; i < end; i++ {
		if strings.TrimSpace(lines[i]) != "" {
			insertAt = i + 1
		}
	}
	lines = append(lines[:insertAt], append([]string{entry}, lines[insertAt:]...)...)
	return joinLines(lines, eol)
}
