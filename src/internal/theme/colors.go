package theme

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

func parseHex(h string) [3]float64 {
	h = strings.TrimPrefix(strings.TrimSpace(h), "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	var out [3]float64
	for i := 0; i < 3; i++ {
		if len(h) < i*2+2 {
			continue
		}
		v, err := strconv.ParseUint(h[i*2:i*2+2], 16, 8)
		if err == nil {
			out[i] = float64(v)
		}
	}
	return out
}

func toHex(c [3]float64) string {
	var b [3]int
	for i, v := range c {
		r := math.RoundToEven(v)
		if r < 0 {
			r = 0
		}
		if r > 255 {
			r = 255
		}
		b[i] = int(r)
	}
	return fmt.Sprintf("#%02x%02x%02x", b[0], b[1], b[2])
}

func Mix(a, b string, t float64) string {
	pa, pb := parseHex(a), parseHex(b)
	var out [3]float64
	for i := 0; i < 3; i++ {
		out[i] = pa[i] + (pb[i]-pa[i])*t
	}
	return toHex(out)
}

func Luminance(h string) float64 {
	c := parseHex(h)
	return 0.2126*(c[0]/255) + 0.7152*(c[1]/255) + 0.0722*(c[2]/255)
}

func ValidHex(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	_, err := strconv.ParseUint(s[1:], 16, 32)
	return err == nil
}

type Colours struct {
	BG      string   `json:"bg"`
	FG      string   `json:"fg"`
	Accent  string   `json:"accent"`
	Palette []string `json:"palette"`
	Mode    string   `json:"mode"`
	Cursor  string   `json:"cursor"`
	Sel     string   `json:"sel"`
	Title   string   `json:"title"`
	Button  string   `json:"button"`
	SelFG   string   `json:"sel_fg"`
}

func Resolve(t Theme, s State) Colours {
	acc := t.Accent
	over := s.Accent != nil && *s.Accent != ""
	if over {
		acc = *s.Accent
	}
	c := Colours{BG: t.BG, FG: t.FG, Accent: acc, Palette: t.Palette, Mode: t.Mode}
	if over || t.Cursor == "" {
		c.Cursor = acc
	} else {
		c.Cursor = t.Cursor
	}
	if over || t.Sel == "" {
		c.Sel = Mix(t.BG, acc, 0.30)
	} else {
		c.Sel = t.Sel
	}
	if over || t.Title == "" {
		c.Title = acc
	} else {
		c.Title = t.Title
	}
	if t.Button != "" {
		c.Button = t.Button
	} else {
		c.Button = t.Palette[13]
	}
	if over || t.SelFG == "" {
		c.SelFG = t.FG
	} else {
		c.SelFG = t.SelFG
	}
	return c
}
