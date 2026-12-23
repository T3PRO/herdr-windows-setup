package theme

import (
	"bytes"
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf16"
)

var wtNamespace = [16]byte{0xf6, 0x5d, 0xdb, 0x7e, 0x70, 0x6b, 0x44, 0x99, 0x8a, 0x50, 0x40, 0x31, 0x3c, 0xaf, 0x51, 0x0a}

func utf16le(s string) []byte {
	u := utf16.Encode([]rune(s))
	out := make([]byte, 0, len(u)*2)
	for _, v := range u {
		out = append(out, byte(v), byte(v>>8))
	}
	return out
}

func uuid5(ns [16]byte, name []byte) [16]byte {
	h := sha1.New()
	h.Write(ns[:])
	h.Write(name)
	sum := h.Sum(nil)
	var id [16]byte
	copy(id[:], sum[:16])
	id[6] = (id[6] & 0x0f) | 0x50
	id[8] = (id[8] & 0x3f) | 0x80
	return id
}

func fmtGUID(id [16]byte) string {
	return fmt.Sprintf("{%x-%x-%x-%x-%x}", id[0:4], id[4:6], id[6:8], id[8:10], id[10:16])
}

func FragmentProfileGUID(appName, profileName string) string {
	appNS := uuid5(wtNamespace, utf16le(appName))
	return fmtGUID(uuid5(appNS, utf16le(profileName)))
}

type WTFont struct {
	Face       string `json:"face"`
	Size       int    `json:"size"`
	CellHeight string `json:"cellHeight,omitempty"`
}

type WTProfile struct {
	Name                          string `json:"name"`
	GUID                          string `json:"guid"`
	Commandline                   string `json:"commandline"`
	StartingDirectory             string `json:"startingDirectory,omitempty"`
	Icon                          string `json:"icon,omitempty"`
	ColorScheme                   string `json:"colorScheme"`
	Font                          WTFont `json:"font"`
	Opacity                       int    `json:"opacity"`
	UseAcrylic                    bool   `json:"useAcrylic"`
	CursorShape                   string `json:"cursorShape"`
	IntenseTextStyle              string `json:"intenseTextStyle"`
	AdjustIndistinguishableColors string `json:"adjustIndistinguishableColors"`
	ScrollbarState                string `json:"scrollbarState"`
	CloseOnExit                   string `json:"closeOnExit"`
	TabColor                      string `json:"tabColor,omitempty"`
}

type WTScheme struct {
	Name                string `json:"name"`
	Background          string `json:"background"`
	Foreground          string `json:"foreground"`
	CursorColor         string `json:"cursorColor"`
	SelectionBackground string `json:"selectionBackground"`
	Black               string `json:"black"`
	Red                 string `json:"red"`
	Green               string `json:"green"`
	Yellow              string `json:"yellow"`
	Blue                string `json:"blue"`
	Purple              string `json:"purple"`
	Cyan                string `json:"cyan"`
	White               string `json:"white"`
	BrightBlack         string `json:"brightBlack"`
	BrightRed           string `json:"brightRed"`
	BrightGreen         string `json:"brightGreen"`
	BrightYellow        string `json:"brightYellow"`
	BrightBlue          string `json:"brightBlue"`
	BrightPurple        string `json:"brightPurple"`
	BrightCyan          string `json:"brightCyan"`
	BrightWhite         string `json:"brightWhite"`
}

type WTFragment struct {
	Profiles []WTProfile `json:"profiles"`
	Schemes  []WTScheme  `json:"schemes"`
}

type WTOptions struct {
	AppName     string
	ProfileName string
	HerdrExe    string
	IconPath    string
	StartDir    string
}

var cursorShapes = map[string]string{"block": "filledBox", "ibeam": "bar", "underline": "underscore"}

func lineToCellHeight(line float64) string {
	if line <= 1.0005 {
		return ""
	}
	return fmt.Sprintf("%.2f", line*1.2)
}

func quoteCmd(p string) string {
	if strings.ContainsAny(p, " \t") && !strings.HasPrefix(p, "\"") {
		return "\"" + p + "\""
	}
	return p
}

func BuildFragment(t Theme, s State, o WTOptions) WTFragment {
	c := Resolve(t, s)
	p := c.Palette
	scheme := WTScheme{
		Name: "Herdr - " + t.Name, Background: c.BG, Foreground: c.FG, CursorColor: c.Cursor, SelectionBackground: c.Sel,
		Black: p[0], Red: p[1], Green: p[2], Yellow: p[3], Blue: p[4], Purple: p[5], Cyan: p[6], White: p[7],
		BrightBlack: p[8], BrightRed: p[9], BrightGreen: p[10], BrightYellow: p[11], BrightBlue: p[12],
		BrightPurple: p[13], BrightCyan: p[14], BrightWhite: p[15],
	}
	intense := "bold"
	if s.BrightBold {
		intense = "all"
	}
	shape := cursorShapes[s.Cursor]
	if shape == "" {
		shape = "filledBox"
	}
	prof := WTProfile{
		Name: o.ProfileName, GUID: FragmentProfileGUID(o.AppName, o.ProfileName),
		Commandline: quoteCmd(o.HerdrExe), StartingDirectory: o.StartDir, Icon: o.IconPath,
		ColorScheme: scheme.Name,
		Font:        WTFont{Face: s.Font, Size: s.Size, CellHeight: lineToCellHeight(s.Line)},
		Opacity:     s.Opacity, UseAcrylic: false, CursorShape: shape, IntenseTextStyle: intense,
		AdjustIndistinguishableColors: "never", ScrollbarState: "hidden", CloseOnExit: "always", TabColor: c.BG,
	}
	return WTFragment{Profiles: []WTProfile{prof}, Schemes: []WTScheme{scheme}}
}

func MarshalFragment(f WTFragment) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(f)
	return buf.Bytes()
}
