package app

import (
	_ "embed"
	"encoding/json"
	"os"
	"path/filepath"

	"herdrwin/internal/theme"
)

//go:embed web/fonts.json
var fontManifestJSON []byte

type FontFile struct {
	File     string `json:"file"`
	Install  string `json:"install"`
	Family   string `json:"family"`
	Full     string `json:"full"`
	Variable bool   `json:"variable"`
	Weight   int    `json:"weight"`
	Italic   bool   `json:"italic"`
	Outlines string `json:"outlines"`
}

func (f FontFile) RegName() string {
	if f.Outlines == "cff" {
		return f.Full + " (OpenType)"
	}
	return f.Full + " (TrueType)"
}

func FontManifest() []FontFile {
	var out []FontFile
	_ = json.Unmarshal(fontManifestJSON, &out)
	return out
}

type FontChoice struct {
	Family    string `json:"family"`
	Label     string `json:"label"`
	Hint      string `json:"hint"`
	Installed bool   `json:"installed"`
	Bundled   bool   `json:"bundled"`
}

var windowsFonts = []FontChoice{
	{Family: "Cascadia Mono", Label: "Cascadia Mono", Hint: "Windows Terminal default"},
	{Family: "Cascadia Code", Label: "Cascadia Code", Hint: "coding ligatures, Microsoft"},
	{Family: "Consolas", Label: "Consolas", Hint: "Windows classic"},
	{Family: "Lucida Console", Label: "Lucida Console", Hint: "Windows classic, wide"},
	{Family: "Courier New", Label: "Courier New", Hint: "typewriter"},
}

func (p Paths) FontChoices() []FontChoice {
	man := FontManifest()
	have := map[string]bool{}
	for _, m := range man {
		if _, err := os.Stat(filepath.Join(p.FontsDir, m.Install)); err == nil {
			have[m.Family] = true
		}
	}
	bundled := map[string]bool{}
	for _, m := range man {
		bundled[m.Family] = true
	}
	var out []FontChoice
	for _, f := range theme.MonoFonts() {
		if !bundled[f.Family] {
			continue
		}
		out = append(out, FontChoice{Family: f.Family, Label: f.Label, Hint: f.Hint, Installed: have[f.Family], Bundled: true})
	}
	for _, w := range windowsFonts {
		w.Installed = true
		out = append(out, w)
	}
	return out
}

func (p Paths) FontCSS() string {
	css := ""
	for _, m := range FontManifest() {
		if _, err := os.Stat(filepath.Join(p.FontsDir, m.Install)); err != nil {
			continue
		}
		w := "400"
		if m.Variable {
			w = "100 900"
		} else if m.Weight != 400 {
			w = itoa(m.Weight)
		}
		st := "normal"
		if m.Italic {
			st = "italic"
		}
		css += "@font-face{font-family:\"" + m.Family + "\";src:url(\"/fonts/" + m.Install + "\");font-weight:" + w + ";font-style:" + st + ";}\n"
	}
	return css
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
