package theme

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

type goldenTheme struct {
	Theme   string  `json:"theme"`
	State   string  `json:"state"`
	Accent  *string `json:"accent"`
	Block   string  `json:"block"`
	Colours struct {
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
	} `json:"colours"`
}

type golden struct {
	Themes  []goldenTheme `json:"themes"`
	Replace []struct {
		InputName string `json:"input_name"`
		Input     string `json:"input"`
		BlockName string `json:"block_name"`
		Block     string `json:"block"`
		Expected  string `json:"expected"`
	} `json:"replace"`
	Tune []struct {
		Args  []string `json:"args"`
		State State    `json:"state"`
	} `json:"tune"`
}

func loadGolden(t *testing.T) golden {
	raw, err := os.ReadFile("testdata/golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var g golden
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	return g
}

func TestThemeCount(t *testing.T) {
	if n := len(Builtin()); n != 28 {
		t.Fatalf("want 28 themes, got %d", n)
	}
	for _, th := range Builtin() {
		if len(th.Palette) != 16 {
			t.Errorf("%s palette %d", th.ID, len(th.Palette))
		}
	}
}

func TestBlockAndColoursMatchPython(t *testing.T) {
	g := loadGolden(t)
	cat := NewCatalog("")
	for _, gt := range g.Themes {
		st := DefaultState()
		st.Theme = gt.Theme
		st.Accent = gt.Accent
		th := cat.Find(gt.Theme)
		if got := HerdrBlock(th, st); got != gt.Block {
			t.Errorf("%s/%s block differs\n--- got\n%s--- want\n%s", gt.Theme, gt.State, got, gt.Block)
		}
		c := Resolve(th, st)
		want := gt.Colours
		if c.BG != want.BG || c.FG != want.FG || c.Accent != want.Accent || c.Cursor != want.Cursor ||
			c.Sel != want.Sel || c.Title != want.Title || c.Button != want.Button || c.SelFG != want.SelFG ||
			c.Mode != want.Mode || !reflect.DeepEqual(c.Palette, want.Palette) {
			t.Errorf("%s/%s colours differ: got %+v want %+v", gt.Theme, gt.State, c, want)
		}
	}
}

func TestReplaceThemeSectionMatchesPython(t *testing.T) {
	g := loadGolden(t)
	for _, r := range g.Replace {
		if got := ReplaceThemeSection(r.Input, r.Block); got != r.Expected {
			t.Errorf("%s+%s differs\n--- got\n%q\n--- want\n%q", r.InputName, r.BlockName, got, r.Expected)
		}
	}
}

func TestReplaceKeepsCRLF(t *testing.T) {
	in := "onboarding = false\r\n\r\n[ui]\r\nwindow_title = \"x\"\r\n"
	out := ReplaceThemeSection(in, "[theme]\nname = \"a\"\n")
	if strings.Contains(strings.ReplaceAll(out, "\r\n", ""), "\n") {
		t.Fatalf("mixed line endings: %q", out)
	}
	if !strings.Contains(out, "[theme]\r\n") {
		t.Fatalf("theme block missing: %q", out)
	}
}

func TestTuneMatchesPython(t *testing.T) {
	g := loadGolden(t)
	cat := NewCatalog("")
	for _, tc := range g.Tune {
		s := DefaultState()
		acc := "#123456"
		s.Accent = &acc
		if err := s.Tune(tc.Args); err != nil {
			t.Fatal(err)
		}
		s.Normalize(cat)
		w := tc.State
		if s.Size != w.Size || s.Opacity != w.Opacity || s.Line != w.Line || s.Letter != w.Letter ||
			s.Font != w.Font || s.Cursor != w.Cursor || s.Blink != w.Blink || s.BrightBold != w.BrightBold ||
			(s.Accent == nil) != (w.Accent == nil) || (s.Accent != nil && *s.Accent != *w.Accent) {
			t.Errorf("tune %v: got %+v want %+v", tc.Args, s, w)
		}
	}
}

func TestSetKey(t *testing.T) {
	in := "[ui]\nwindow_title = \"x\"\n# host_cursor = \"auto\"\n\n[ui.sound]\nenabled = true\n"
	out := SetKey(in, "ui", "host_cursor", "\"native\"", false)
	want := "[ui]\nwindow_title = \"x\"\n# host_cursor = \"auto\"\nhost_cursor = \"native\"\n\n[ui.sound]\nenabled = true\n"
	if out != want {
		t.Fatalf("insert:\n%q\nwant\n%q", out, want)
	}
	if again := SetKey(out, "ui", "host_cursor", "\"native\"", false); again != out {
		t.Fatalf("not idempotent: %q", again)
	}
	if back := SetKey(out, "ui", "host_cursor", "", true); back != in {
		t.Fatalf("remove:\n%q\nwant\n%q", back, in)
	}
	if got := SetKey("a = 1\n", "ui", "host_cursor", "\"native\"", false); got != "a = 1\n\n[ui]\nhost_cursor = \"native\"\n" {
		t.Fatalf("new section: %q", got)
	}
	if got := SetKey("a = 1\n", "ui", "host_cursor", "", true); got != "a = 1\n" {
		t.Fatalf("remove from missing: %q", got)
	}
}

func TestFragmentGUIDMatchesMicrosoftExample(t *testing.T) {
	if got := FragmentProfileGUID("Git", "Git Bash"); got != "{2ece5bfe-50ed-5f3a-ab87-5cd4baafed2b}" {
		t.Fatalf("guid %s", got)
	}
}

func TestMixRoundsHalfToEven(t *testing.T) {
	if got := Mix("#000000", "#010101", 0.5); got != "#000000" {
		t.Fatalf("round half even: %s", got)
	}
	if got := Mix("#010101", "#020202", 0.5); got != "#020202" {
		t.Fatalf("round half even up: %s", got)
	}
}
