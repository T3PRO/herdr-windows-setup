package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"herdrwin/internal/theme"
)

func newTestServer(t *testing.T, page string) (*Server, http.Handler) {
	t.Helper()
	c, _ := sandbox(t, true)
	c.Run = fakeHerdr("0.9.5")
	s := NewServer(c, page, stagedPayload(t))
	return s, s.Handler()
}

func do(h http.Handler, method, path string, body any, mods ...func(*http.Request)) *httptest.ResponseRecorder {
	var rd *bytes.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	} else {
		rd = bytes.NewReader(nil)
	}
	r := httptest.NewRequest(method, path, rd)
	r.Host = "127.0.0.1:5555"
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	for _, m := range mods {
		m(r)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func withCookie(s *Server) func(*http.Request) {
	return func(r *http.Request) { r.AddCookie(&http.Cookie{Name: "ht", Value: s.Token}) }
}

func TestServerRejectsUnauthenticatedAndForeignRequests(t *testing.T) {
	s, h := newTestServer(t, "appearance")
	if w := do(h, "GET", "/api/appearance", nil); w.Code != 403 {
		t.Errorf("no cookie: %d", w.Code)
	}
	if w := do(h, "GET", "/api/appearance", nil, func(r *http.Request) { r.AddCookie(&http.Cookie{Name: "ht", Value: "wrong"}) }); w.Code != 403 {
		t.Errorf("wrong cookie: %d", w.Code)
	}
	if w := do(h, "GET", "/api/appearance", nil, withCookie(s), func(r *http.Request) { r.Host = "evil.example.com" }); w.Code != 403 {
		t.Errorf("foreign host (DNS rebinding): %d", w.Code)
	}
	w := do(h, "POST", "/api/appearance/apply", nil, withCookie(s), func(r *http.Request) {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	})
	if w.Code != http.StatusUnsupportedMediaType {
		t.Errorf("form post: %d", w.Code)
	}
	if w := do(h, "GET", "/?t="+s.Token, nil); w.Code != http.StatusFound || !strings.Contains(w.Header().Get("Set-Cookie"), "HttpOnly") {
		t.Errorf("token exchange: %d %q", w.Code, w.Header().Get("Set-Cookie"))
	}
	if w := do(h, "GET", "/?t=nope", nil); w.Code != 403 {
		t.Errorf("bad token: %d", w.Code)
	}
}

func TestAppearanceRoundTrip(t *testing.T) {
	s, h := newTestServer(t, "appearance")
	w := do(h, "GET", "/api/appearance", nil, withCookie(s))
	if w.Code != 200 {
		t.Fatalf("get: %d %s", w.Code, w.Body)
	}
	var d struct {
		State  theme.State   `json:"state"`
		Themes []theme.Theme `json:"themes"`
		Fonts  []FontChoice  `json:"fonts"`
		Result Result        `json:"result"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if len(d.Themes) != 28 || len(d.Fonts) < 20 || d.Result.Preview["accent"] == "" {
		t.Fatalf("payload incomplete: themes=%d fonts=%d", len(d.Themes), len(d.Fonts))
	}
	st := d.State
	st.Theme, st.Size, st.Opacity = "dracula", 12, 90
	w = do(h, "POST", "/api/appearance/apply", st, withCookie(s))
	if w.Code != 200 {
		t.Fatalf("apply: %d %s", w.Code, w.Body)
	}
	var res Result
	_ = json.Unmarshal(w.Body.Bytes(), &res)
	if res.Theme.ID != "dracula" || res.State.Size != 12 || res.Base != "dracula" {
		t.Errorf("result: %+v", res)
	}
	cfg, _ := os.ReadFile(s.C.P.ConfigTOML)
	if !strings.Contains(string(cfg), `name = "dracula"`) {
		t.Errorf("config not updated:\n%s", cfg)
	}
	bad := do(h, "POST", "/api/appearance/apply", map[string]any{"theme": "dracula", "size": "not a number"}, withCookie(s))
	if bad.Code != 400 {
		t.Errorf("bad body: %d", bad.Code)
	}
}

func TestInstallInfoNeverSendsNullLists(t *testing.T) {
	s, h := newTestServer(t, "installer")
	w := do(h, "GET", "/api/install/info", nil, withCookie(s))
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(w.Body.Bytes(), &raw)
	var opts map[string]json.RawMessage
	_ = json.Unmarshal(raw["options"], &opts)
	if string(opts["integrations"]) == "null" {
		t.Fatal(`options.integrations is null; the page script would crash`)
	}
	if string(raw["agents"]) == "null" {
		t.Fatal("agents is null")
	}
	if !strings.Contains(w.Body.String(), `"bundled_herdr":"0.9.5"`) {
		t.Errorf("bundled version missing: %s", w.Body)
	}
}

func TestInstallStartRunsAndReportsLog(t *testing.T) {
	s, h := newTestServer(t, "installer")
	opts := s.C.DefaultOptions()
	opts.Integrations = []string{}
	if w := do(h, "POST", "/api/install/start", opts, withCookie(s)); w.Code != 202 {
		t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	var last struct {
		Lines    []string `json:"lines"`
		Finished bool     `json:"finished"`
		Error    string   `json:"error"`
	}
	for i := 0; i < 400 && !last.Finished; i++ {
		w := do(h, "GET", "/api/install/log?since=0", nil, withCookie(s))
		_ = json.Unmarshal(w.Body.Bytes(), &last)
		if !last.Finished {
			waitMs(25)
		}
	}
	if !last.Finished || last.Error != "" {
		t.Fatalf("not finished or failed: %+v", last)
	}
	if !strings.Contains(strings.Join(last.Lines, "\n"), "[8/8]") {
		t.Errorf("no final step: %v", last.Lines)
	}
}

func TestFontsServedFromPayloadAndManifestOnly(t *testing.T) {
	s, h := newTestServer(t, "installer")
	m := FontManifest()[0]
	w := do(h, "GET", "/fonts/"+m.Install, nil, withCookie(s))
	if w.Code != 200 || w.Body.Len() < 1000 {
		t.Fatalf("font: %d len=%d", w.Code, w.Body.Len())
	}
	for _, p := range []string{"/fonts/../../etc/passwd", "/fonts/unknown.ttf", "/fonts/" + filepath.ToSlash("..\\x")} {
		if w := do(h, "GET", p, nil, withCookie(s)); w.Code == 200 {
			t.Errorf("%s served", p)
		}
	}
	css := do(h, "GET", "/fonts.css", nil, withCookie(s)).Body.String()
	if !strings.Contains(css, `"Source Code Pro"`) {
		t.Errorf("fonts.css lacks Source Code Pro")
	}
}

func TestPagesServeWithoutPlaceholders(t *testing.T) {
	for _, page := range []string{"installer", "appearance"} {
		s, h := newTestServer(t, page)
		w := do(h, "GET", "/", nil, withCookie(s))
		if w.Code != 200 || !strings.Contains(w.Body.String(), "<script") || w.Body.Len() < 2000 {
			t.Errorf("%s page: %d len=%d", page, w.Code, w.Body.Len())
		}
		for _, a := range []string{"/shared.css", "/shared.js"} {
			if w := do(h, "GET", a, nil, withCookie(s)); w.Code != 200 || w.Body.Len() < 500 {
				t.Errorf("%s %s: %d", page, a, w.Code)
			}
		}
	}
}
