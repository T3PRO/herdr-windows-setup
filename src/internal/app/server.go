package app

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"herdrwin/internal/theme"
	"herdrwin/internal/winos"
)

//go:embed web/installer.html web/appearance.html web/shared.css web/shared.js web/icon.png
var webFS embed.FS

type Server struct {
	C     *Ctx
	Page  string
	Token string
	Src   fs.FS

	mu       sync.Mutex
	lines    []string
	running  bool
	finished bool
	failure  string
	lastPing time.Time
	pinged   bool
	quit     chan struct{}
	quitOnce sync.Once
	logFile  *os.File
}

func newToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func NewServer(c *Ctx, page string, src fs.FS) *Server {
	s := &Server{C: c, Page: page, Token: newToken(), Src: src, quit: make(chan struct{})}
	if page == "installer" {
		path := filepath.Join(c.P.Env.Temp, "HerdrSetup.log")
		_ = os.MkdirAll(c.P.Env.Temp, 0o755)
		if f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
			s.logFile = f
			fmt.Fprintf(f, "---- %s ----\n", time.Now().Format(time.RFC3339))
		}
	}
	return s
}

func (s *Server) LogPath() string { return filepath.Join(s.C.P.Env.Temp, "HerdrSetup.log") }

func (s *Server) addLine(line string) {
	s.mu.Lock()
	s.lines = append(s.lines, line)
	s.mu.Unlock()
	if s.logFile != nil {
		fmt.Fprintln(s.logFile, line)
	}
}

func (s *Server) Stop() { s.quitOnce.Do(func() { close(s.quit) }) }

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func (s *Server) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if host != "127.0.0.1" && host != "localhost" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if t := r.URL.Query().Get("t"); t != "" && t == s.Token && r.Method == http.MethodGet && r.URL.Path == "/" {
			http.SetCookie(w, &http.Cookie{Name: "ht", Value: s.Token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		ck, err := r.Cookie("ht")
		if err != nil || ck.Value != s.Token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodPost && !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			http.Error(w, "bad content type", http.StatusUnsupportedMediaType)
			return
		}
		next(w, r)
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	static := func(name, ctype string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			data, err := webFS.ReadFile("web/" + name)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", ctype)
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(data)
		}
	}
	mux.HandleFunc("/", s.guard(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		static(s.Page+".html", "text/html; charset=utf-8")(w, r)
	}))
	mux.HandleFunc("/shared.css", s.guard(static("shared.css", "text/css; charset=utf-8")))
	mux.HandleFunc("/shared.js", s.guard(static("shared.js", "application/javascript; charset=utf-8")))
	mux.HandleFunc("/icon.png", s.guard(static("icon.png", "image/png")))
	mux.HandleFunc("/favicon.ico", s.guard(static("icon.png", "image/png")))
	mux.HandleFunc("/fonts.css", s.guard(s.fontsCSS))
	mux.HandleFunc("/fonts/", s.guard(s.fontFile))
	mux.HandleFunc("/api/ping", s.guard(s.ping))
	mux.HandleFunc("/api/quit", s.guard(func(w http.ResponseWriter, r *http.Request) { s.Stop(); writeJSON(w, 200, map[string]bool{"ok": true}) }))
	mux.HandleFunc("/api/launch", s.guard(s.launch))
	mux.HandleFunc("/api/open", s.guard(s.openTool))
	mux.HandleFunc("/api/appearance", s.guard(s.appearanceGet))
	mux.HandleFunc("/api/appearance/apply", s.guard(s.appearanceApply))
	mux.HandleFunc("/api/install/info", s.guard(s.installInfo))
	mux.HandleFunc("/api/install/start", s.guard(s.installStart))
	mux.HandleFunc("/api/install/log", s.guard(s.installLog))
	mux.HandleFunc("/api/install/uninstall", s.guard(s.uninstall))
	return mux
}

func (s *Server) ping(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.lastPing, s.pinged = time.Now(), true
	s.mu.Unlock()
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) fontPayloadFile(install string) (string, bool) {
	for _, m := range FontManifest() {
		if m.Install == install {
			return m.File, true
		}
	}
	return "", false
}

func (s *Server) fontsCSS(w http.ResponseWriter, r *http.Request) {
	css := ""
	for _, m := range FontManifest() {
		have := winos.Exists(filepath.Join(s.C.P.FontsDir, m.Install))
		if !have && s.Src != nil {
			if f, err := s.Src.Open("fonts/" + m.File); err == nil {
				f.Close()
				have = true
			}
		}
		if !have {
			continue
		}
		wt := "400"
		if m.Variable {
			wt = "100 900"
		} else if m.Weight != 400 {
			wt = fmt.Sprint(m.Weight)
		}
		st := "normal"
		if m.Italic {
			st = "italic"
		}
		css += fmt.Sprintf("@font-face{font-family:%q;src:url(\"/fonts/%s\");font-weight:%s;font-style:%s;}\n", m.Family, m.Install, wt, st)
	}
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	_, _ = io.WriteString(w, css)
}

func (s *Server) fontFile(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/fonts/")
	file, ok := s.fontPayloadFile(name)
	if !ok {
		http.NotFound(w, r)
		return
	}
	data, err := os.ReadFile(filepath.Join(s.C.P.FontsDir, name))
	if err != nil && s.Src != nil {
		data, err = fs.ReadFile(s.Src, "fonts/"+file)
	}
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "font/ttf")
	w.Header().Set("Cache-Control", "max-age=3600")
	_, _ = w.Write(data)
}

type envInfo struct {
	Windows      bool   `json:"windows"`
	WT           bool   `json:"wt"`
	Herdr        string `json:"herdr"`
	HerdrVersion string `json:"herdr_version"`
	Light        bool   `json:"light"`
	Browser      string `json:"browser"`
}

func (s *Server) env() envInfo {
	c := s.C
	_, kind := winos.FindBrowser(c.P.Env)
	return envInfo{Windows: winos.IsWindows, WT: winos.FindWT(c.P.Env) != "", Herdr: c.P.HerdrExe(),
		HerdrVersion: c.HerdrVersion(), Light: c.Light(), Browser: kind}
}

func (s *Server) launch(w http.ResponseWriter, r *http.Request) {
	msgs, err := s.C.Launch()
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "messages": msgs})
}

func (s *Server) openTool(w http.ResponseWriter, r *http.Request) {
	var req struct {
		What string `json:"what"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<12)).Decode(&req)
	if req.What != "appearance" {
		fail(w, 400, "unknown tool")
		return
	}
	exe := s.C.P.LaunchExe()
	if !winos.Exists(exe) {
		fail(w, 404, "the Herdr tools are not installed yet")
		return
	}
	if err := winos.StartDetached(exe, "appearance"); err != nil {
		fail(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (c *Ctx) preview(st theme.State) Result {
	st.Normalize(c.Cat)
	t := st.Resolve(c.Cat, c.Light())
	base, tokens := theme.HerdrTokens(t, st)
	return Result{Theme: t, State: st, Base: base, Tokens: tokens, Preview: theme.PreviewTokens(t, st), Colours: theme.Resolve(t, st)}
}

func (s *Server) appearanceGet(w http.ResponseWriter, r *http.Request) {
	c := s.C
	st := c.LoadState()
	writeJSON(w, 200, map[string]any{
		"state": st, "themes": c.Cat.All(), "fonts": c.P.FontChoices(), "cursors": theme.Cursors(),
		"result": c.preview(st), "env": s.env(), "defaults": theme.DefaultState(),
	})
}

func (s *Server) appearanceApply(w http.ResponseWriter, r *http.Request) {
	var st theme.State
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&st); err != nil {
		fail(w, 400, "bad request: "+err.Error())
		return
	}
	res, err := s.C.Apply(st)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, res)
}

type agentInfo struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Detected bool   `json:"detected"`
}

func (s *Server) installInfo(w http.ResponseWriter, r *http.Request) {
	c := s.C
	opts := c.DefaultOptions()
	in := &Installer{C: c, Src: s.Src}
	pin, _ := in.readPinned()
	var m Manifest
	installed := false
	if raw, err := os.ReadFile(c.P.ManifestFile()); err == nil && json.Unmarshal(raw, &m) == nil {
		installed = true
	}
	labels := map[string]string{"claude": "Claude Code", "codex": "Codex", "antigravity-cli": "Antigravity CLI"}
	var agents []agentInfo
	det := map[string]bool{}
	for _, id := range c.DetectAgents() {
		det[id] = true
	}
	for _, id := range agentOrder {
		agents = append(agents, agentInfo{ID: id, Label: labels[id], Detected: det[id]})
	}
	seed := theme.DefaultState()
	if raw, err := fs.ReadFile(s.Src, "seed/appearance.json"); err == nil {
		_ = json.Unmarshal(raw, &seed)
	}
	if winos.Exists(c.P.StateFile) {
		seed = c.LoadState()
	}
	var fontFamilies = map[string]bool{}
	for _, f := range FontManifest() {
		fontFamilies[f.Family] = true
	}
	writeJSON(w, 200, map[string]any{
		"options": opts, "agents": agents, "installed": installed, "manifest": m,
		"bundled_herdr": pin.Version, "env": s.env(), "preview": c.preview(seed),
		"font_families": len(fontFamilies), "font_files": len(FontManifest()),
		"install_dir": c.P.InstallDir, "log_path": s.LogPath(), "tools_version": ToolsVersion,
	})
}

func (s *Server) installStart(w http.ResponseWriter, r *http.Request) {
	var o InstallOptions
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&o); err != nil {
		fail(w, 400, "bad request: "+err.Error())
		return
	}
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		fail(w, 409, "setup is already running")
		return
	}
	s.running, s.finished, s.failure, s.lines = true, false, "", nil
	s.mu.Unlock()
	go func() {
		in := &Installer{C: s.C, Src: s.Src, Log: s.addLine}
		err := in.Run(o)
		s.mu.Lock()
		s.running, s.finished = false, true
		if err != nil {
			s.failure = err.Error()
		}
		s.mu.Unlock()
		if err != nil {
			s.addLine("FAILED: " + err.Error())
		}
	}()
	writeJSON(w, 202, map[string]bool{"started": true})
}

func (s *Server) installLog(w http.ResponseWriter, r *http.Request) {
	var since int
	fmt.Sscanf(r.URL.Query().Get("since"), "%d", &since)
	s.mu.Lock()
	defer s.mu.Unlock()
	if since < 0 || since > len(s.lines) {
		since = 0
	}
	writeJSON(w, 200, map[string]any{"lines": s.lines[since:], "next": len(s.lines), "running": s.running, "finished": s.finished, "error": s.failure})
}

func (s *Server) uninstall(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.lines, s.finished, s.failure, s.running = nil, false, "", true
	s.mu.Unlock()
	go func() {
		err := s.C.Uninstall(s.addLine)
		s.mu.Lock()
		s.running, s.finished = false, true
		if err != nil {
			s.failure = err.Error()
		}
		s.mu.Unlock()
		s.addLine("Done.")
	}()
	writeJSON(w, 202, map[string]bool{"started": true})
}

var ErrNoWindow = errors.New("no browser window could be opened")

func (s *Server) Run() error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()
	url := fmt.Sprintf("http://127.0.0.1:%d/?t=%s", ln.Addr().(*net.TCPAddr).Port, s.Token)
	if v := os.Getenv("HERDRWIN_PRINT_URL"); v != "" {
		fmt.Println(url)
	}
	if os.Getenv("HERDRWIN_NO_WINDOW") == "" {
		browser, _ := winos.FindBrowser(s.C.P.Env)
		opened := false
		if browser != "" {
			if cmd, err := winos.OpenAppWindow(browser, url, s.C.P.UIProfileDir(), 1160, 800); err == nil {
				opened = true
				go func() { _ = cmd.Wait() }()
			}
		}
		if !opened {
			if err := winos.OpenDefaultBrowser(url); err != nil {
				return fmt.Errorf("%w: %v", ErrNoWindow, err)
			}
		}
	}
	started := time.Now()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-s.quit:
			return nil
		case <-tick.C:
			s.mu.Lock()
			pinged, last, busy := s.pinged, s.lastPing, s.running
			s.mu.Unlock()
			if busy {
				continue
			}
			if !pinged && time.Since(started) > 90*time.Second {
				return errors.New("the window never connected")
			}
			if pinged && time.Since(last) > 20*time.Second {
				return nil
			}
		}
	}
}
