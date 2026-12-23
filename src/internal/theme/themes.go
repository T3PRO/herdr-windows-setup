package theme

import (
	_ "embed"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

//go:embed themedata.json
var themeDataJSON []byte

type Header struct {
	Edge      string `json:"edge"`
	Mid       string `json:"mid"`
	End       string `json:"end"`
	DimBorder string `json:"dim_border"`
	DimTitle  string `json:"dim_title"`
	Hover     string `json:"hover"`
}

type Theme struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Mode    string   `json:"mode"`
	Group   string   `json:"group"`
	Base    string   `json:"base,omitempty"`
	BG      string   `json:"bg"`
	FG      string   `json:"fg"`
	Accent  string   `json:"accent"`
	Cursor  string   `json:"cursor,omitempty"`
	Sel     string   `json:"sel,omitempty"`
	SelFG   string   `json:"sel_fg,omitempty"`
	Title   string   `json:"title,omitempty"`
	Button  string   `json:"button,omitempty"`
	Header  *Header  `json:"header,omitempty"`
	Palette []string `json:"palette"`
}

type FontChoice struct {
	Family string `json:"family"`
	Label  string `json:"label"`
	Hint   string `json:"hint"`
}

type themeData struct {
	Themes     []Theme      `json:"themes"`
	MonoFonts  []FontChoice `json:"mono_fonts"`
	TitleFonts []string     `json:"title_fonts"`
	Cursors    []string     `json:"cursors"`
	Defaults   State        `json:"defaults"`
}

var data themeData

func init() {
	if err := json.Unmarshal(themeDataJSON, &data); err != nil {
		panic("theme data: " + err.Error())
	}
}

func Builtin() []Theme        { return data.Themes }
func MonoFonts() []FontChoice { return data.MonoFonts }
func Cursors() []string       { return data.Cursors }
func DefaultState() State     { return data.Defaults }

func LoadUserThemes(dir string) ([]Theme, []string) {
	var out []Theme
	var warns []string
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, n := range names {
		raw, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			warns = append(warns, n+": "+err.Error())
			continue
		}
		var t Theme
		if err := json.Unmarshal(raw, &t); err != nil {
			warns = append(warns, n+": "+err.Error())
			continue
		}
		if t.ID == "" || !ValidHex(t.BG) || !ValidHex(t.FG) || !ValidHex(t.Accent) || len(t.Palette) != 16 {
			warns = append(warns, n+": needs id, bg, fg, accent and 16 palette colours")
			continue
		}
		if t.Name == "" {
			t.Name = t.ID
		}
		if t.Mode == "" {
			if Luminance(t.BG) > 0.5 {
				t.Mode = "light"
			} else {
				t.Mode = "dark"
			}
		}
		t.Group = "Custom"
		out = append(out, t)
	}
	return out, warns
}

type Catalog struct{ list []Theme }

func NewCatalog(userDir string) Catalog {
	list := append([]Theme{}, data.Themes...)
	seen := map[string]bool{}
	for _, t := range list {
		seen[t.ID] = true
	}
	user, _ := LoadUserThemes(userDir)
	for _, t := range user {
		if !seen[t.ID] {
			list = append(list, t)
		}
	}
	return Catalog{list: list}
}

func (c Catalog) All() []Theme { return c.list }

func (c Catalog) Find(id string) Theme {
	for _, t := range c.list {
		if t.ID == id {
			return t
		}
	}
	return c.list[0]
}

func (c Catalog) Has(id string) bool {
	for _, t := range c.list {
		if t.ID == id {
			return true
		}
	}
	return false
}
