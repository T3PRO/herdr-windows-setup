package theme

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type State struct {
	Theme        string  `json:"theme"`
	AutoDark     string  `json:"auto_dark"`
	AutoLight    string  `json:"auto_light"`
	Accent       *string `json:"accent"`
	Font         string  `json:"font"`
	Size         int     `json:"size"`
	Line         float64 `json:"line"`
	Letter       float64 `json:"letter"`
	TitleFont    string  `json:"title_font"`
	Opacity      int     `json:"opacity"`
	Cursor       string  `json:"cursor"`
	Blink        bool    `json:"blink"`
	BrightBold   bool    `json:"bright_bold"`
	NativeCursor bool    `json:"native_cursor"`
}

func LoadState(path string) (State, error) {
	s := DefaultState()
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return s, err
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return DefaultState(), fmt.Errorf("bad %s: %w", path, err)
	}
	return s, nil
}

func SaveState(path string, s State) (bool, error) {
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return false, err
	}
	return WriteIfChanged(path, append(raw, '\n'))
}

func WriteIfChanged(path string, data []byte) (bool, error) {
	if old, err := os.ReadFile(path); err == nil && string(old) == string(data) {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return false, err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		if err2 := os.WriteFile(path, data, 0o644); err2 != nil {
			return false, err2
		}
	}
	return true, nil
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampF(v, lo, hi float64) float64 {
	if math.IsNaN(v) {
		return lo
	}
	return math.Max(lo, math.Min(hi, v))
}

func (s *State) Normalize(cat Catalog) {
	def := DefaultState()
	if s.Theme != "auto" && !cat.Has(s.Theme) {
		s.Theme = def.Theme
	}
	if !cat.Has(s.AutoDark) {
		s.AutoDark = def.AutoDark
	}
	if !cat.Has(s.AutoLight) {
		s.AutoLight = def.AutoLight
	}
	if s.Accent != nil && !ValidHex(strings.ToLower(*s.Accent)) {
		s.Accent = nil
	}
	if s.Accent != nil {
		v := strings.ToLower(*s.Accent)
		s.Accent = &v
	}
	if strings.TrimSpace(s.Font) == "" {
		s.Font = def.Font
	}
	if strings.TrimSpace(s.TitleFont) == "" {
		s.TitleFont = "same"
	}
	s.Size = clampInt(s.Size, 6, 32)
	s.Opacity = clampInt(s.Opacity, 50, 100)
	s.Line = clampF(s.Line, 1.0, 2.0)
	s.Letter = clampF(s.Letter, 1.0, 1.5)
	ok := false
	for _, c := range Cursors() {
		if c == s.Cursor {
			ok = true
		}
	}
	if !ok {
		s.Cursor = def.Cursor
	}
}

func (s State) Resolve(cat Catalog, prefersLight bool) Theme {
	if s.Theme == "auto" {
		if prefersLight {
			return cat.Find(s.AutoLight)
		}
		return cat.Find(s.AutoDark)
	}
	return cat.Find(s.Theme)
}

func (s *State) Tune(args []string) error {
	alias := map[string]string{"line-height": "line", "spacing": "letter", "title": "title_font", "bold": "bright_bold", "native-cursor": "native_cursor"}
	for _, a := range args {
		k, v, ok := strings.Cut(a, "=")
		if !ok {
			return fmt.Errorf("bad tune argument: %s (use key=value)", a)
		}
		if n, found := alias[k]; found {
			k = n
		}
		truthy := func() bool {
			switch strings.ToLower(v) {
			case "1", "true", "on", "yes":
				return true
			}
			return false
		}
		switch k {
		case "theme":
			s.Theme = v
		case "auto_dark":
			s.AutoDark = v
		case "auto_light":
			s.AutoLight = v
		case "font":
			s.Font = v
		case "title_font":
			s.TitleFont = v
		case "size", "opacity":
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return fmt.Errorf("%s needs a number", k)
			}
			if k == "size" {
				s.Size = int(f)
			} else {
				s.Opacity = int(f)
			}
		case "line", "letter":
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return fmt.Errorf("%s needs a number", k)
			}
			if k == "line" {
				s.Line = f
			} else {
				s.Letter = f
			}
		case "blink":
			s.Blink = truthy()
		case "bright_bold":
			s.BrightBold = truthy()
		case "native_cursor":
			s.NativeCursor = truthy()
		case "cursor":
			s.Cursor = v
		case "accent":
			switch strings.ToLower(v) {
			case "", "default", "none", "reset":
				s.Accent = nil
			default:
				s.Accent = &v
			}
		default:
			return fmt.Errorf("unknown key %s; keys: theme auto_dark auto_light accent font size line letter title_font opacity cursor blink bright_bold native_cursor", k)
		}
	}
	return nil
}
