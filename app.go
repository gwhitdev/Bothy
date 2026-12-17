// Package bothy is a web framework. You declare a typed action one time. People
// use it as a form. Programs use it as a JSON API and as an MCP tool.
package bothy

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"bothy/h"
	"bothy/sqlite"
	"bothy/ui"
)

//go:embed assets
var assets embed.FS

const (
	maxBody = 1 << 20
	csp     = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"
)

// Config holds the settings of an App. New reads them from the environment.
type Config struct {
	Name       string
	Addr       string        // BOTHY_ADDR, or ":"+PORT. Default 127.0.0.1:8080.
	DataDir    string        // BOTHY_DATA. Default "data".
	Secret     string        // BOTHY_SECRET, 32 characters or more. Default: made and kept in DataDir.
	Hosts      []string      // BOTHY_HOSTS, with commas. The host names that the app answers to.
	TrustProxy bool          // BOTHY_PROXY=1. Read the client address from X-Forwarded-For.
	LockWait   time.Duration // The time to wait for the data folder. Default 15 seconds.
}

// App is one web application.
type App struct {
	// Users finds the user for a browser session. It runs on each request, so
	// a user that you delete loses access immediately.
	Users func(id string) (User, bool)
	// Tokens finds the user for a bearer token. Programs use tokens.
	Tokens func(token string) (User, bool)
	// SignInPath is the page for people who are not signed in.
	SignInPath string
	// Nav adds more to the page header.
	Nav func(c *Ctx) h.Node
	// Start runs one time, before the server accepts requests.
	Start func()
	// Style is CSS that the app adds to the base style.
	Style string
	// Funcs adds functions for templates. Set it before you call Templates.
	Funcs map[string]any
	// Script is JavaScript that the app adds. Use bothy.mount in it.
	Script string
	Log    *slog.Logger

	cfg       Config
	secret    []byte
	mux       *http.ServeMux
	actions   map[string]*action
	order     []*action
	pages     []pageInfo
	tables    map[string]bool
	broker    *broker
	limits    *limiter
	approvals *approvals
	once      sync.Once
	handler   http.Handler
	lock      *os.File
	hasRules  bool
	views     *views
	db        *database
	jobs      []func()
	menu      []*Route      // The pages to link in the header. App.Menu sets it.
	unchecked []string      // Calls in templates that checkViews cannot check, for "describe".
	declared  []declaration // For "describe": what each line of the app declares.
	building  bool          // Bothy declares its own pages, so no line of the app is the cause.
	ctx       context.Context
	cancel    context.CancelFunc
	refs      map[string]*refInfo
	owned     map[string]string // The owner column of each table that has one.
}

type pageInfo struct {
	Path  string `json:"path"`
	Title string `json:"title"`
	Who   string `json:"who"`
	At    string `json:"at,omitempty"`
	who   Policy
}

// New makes an App with settings from the environment.
func New(name string) *App {
	cfg := Config{Name: name, Addr: os.Getenv("BOTHY_ADDR"), DataDir: os.Getenv("BOTHY_DATA"),
		Secret: os.Getenv("BOTHY_SECRET"), TrustProxy: os.Getenv("BOTHY_PROXY") == "1"}
	if command() == "backup" {
		if len(os.Args) != 3 {
			fatal("Use: app backup file.db")
		}
		dir := cfg.DataDir
		if dir == "" {
			dir = "data"
		}
		if err := backup(dbPath(dir), os.Args[2]); err != nil {
			fatal("The backup failed: " + err.Error())
		}
		os.Exit(0)
	}
	if describing() { // Do not touch the data of an app that runs now.
		dir, err := os.MkdirTemp("", "bothy-describe-")
		if err != nil {
			panic(err)
		}
		cfg.DataDir = dir
	}
	if p := os.Getenv("PORT"); cfg.Addr == "" && p != "" {
		cfg.Addr = ":" + p
	}
	for _, s := range strings.Split(os.Getenv("BOTHY_HOSTS"), ",") {
		if s = strings.TrimSpace(s); s != "" {
			cfg.Hosts = append(cfg.Hosts, s)
		}
	}
	return NewWith(cfg)
}

// NewWith makes an App with the settings that you give.
func NewWith(cfg Config) *App {
	if cfg.Addr == "" {
		cfg.Addr = "127.0.0.1:8080"
	}
	if cfg.DataDir == "" {
		cfg.DataDir = "data"
	}
	if cfg.Secret != "" && len(cfg.Secret) < 32 {
		panic("bothy: BOTHY_SECRET must have 32 characters or more")
	}
	a := &App{cfg: cfg, Log: slog.Default(), mux: http.NewServeMux(), actions: map[string]*action{},
		tables: map[string]bool{}, broker: newBroker(), limits: newLimiter(), approvals: newApprovals()}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		panic("bothy: cannot make the data folder: " + err.Error())
	}
	a.ctx, a.cancel = context.WithCancel(context.Background())
	a.refs, a.owned = map[string]*refInfo{}, map[string]string{}
	a.lockData()
	if cfg.Secret != "" {
		a.secret = []byte(cfg.Secret)
	} else {
		a.secret = loadSecret(filepath.Join(cfg.DataDir, "secret"))
	}
	var err error
	if a.db, err = openDatabase(dbPath(cfg.DataDir)); err != nil {
		panic("bothy: cannot open the database: " + err.Error())
	}
	return a
}

func command() string {
	if len(os.Args) > 1 {
		return os.Args[1]
	}
	return ""
}
func fatal(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}
func describing() bool { return command() == "describe" }

// lockData permits one process for each data folder. It waits, because during
// a deployment the old process can need some seconds to stop.
func (a *App) lockData() {
	f, err := os.OpenFile(filepath.Join(a.cfg.DataDir, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		panic("bothy: cannot lock the data folder: " + err.Error())
	}
	for end := time.Now().Add(a.cfg.lockWait()); ; time.Sleep(100 * time.Millisecond) {
		if err = tryLock(f); err == nil {
			a.lock = f
			return
		}
		if time.Now().After(end) {
			f.Close()
			panic("bothy: a different process uses the data folder " + a.cfg.DataDir)
		}
	}
}

func (c Config) lockWait() time.Duration {
	if c.LockWait == 0 {
		return 15 * time.Second
	}
	return c.LockWait
}

// Close releases the data folder. Run does this for you. Tests need it.
func (a *App) Close() {
	a.cancel()
	a.broker.close()
	a.db.close()
	a.lock.Close()
}

func loadSecret(path string) []byte {
	b, err := os.ReadFile(path)
	if err == nil && len(b) >= 32 {
		return b
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		panic("bothy: cannot read the secret: " + err.Error())
	}
	k := make([]byte, 32)
	rand.Read(k)
	b = []byte(hex.EncodeToString(k))
	if err := os.WriteFile(path, b, 0o600); err != nil {
		panic("bothy: cannot keep the secret: " + err.Error())
	}
	return b
}

// Page adds a page without parameters, and returns its handle. For a path
// such as "/notes/{id}", use PageFor. A page cannot change data. Only an
// action can.
func (a *App) Page(path, title string, who Policy, view func(c *Ctx) (h.Node, error)) *Route {
	a.checkPage(path, who)
	for _, m := range paramPattern.FindAllString(path, -1) {
		if name, _ := paramName(m); name != "$" {
			mistake("bothy: page " + path + " has {" + name + "}. Use bothy.PageFor, with a struct for the parameters")
		}
	}
	return a.page(path, title, who, view)
}

func (a *App) page(path, title string, who Policy, view func(c *Ctx) (h.Node, error)) *Route {
	r := &Route{app: a, path: path, title: title, who: who}
	at := a.line()
	a.pages = append(a.pages, pageInfo{path, title, who.name, at, who})
	a.declare(at, "page "+path+": "+who.name)
	if strings.HasSuffix(path, "/") {
		path += "{$}"
	}
	a.mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
		c := a.newCtx(w, r)
		defer c.finish(false)
		c.title = title
		if !who.allows(c) {
			if c.User.ID == "" && a.SignInPath != "" && r.URL.Path != a.SignInPath {
				http.Redirect(w, r, a.SignInPath, http.StatusSeeOther)
				return
			}
			a.errorPage(c, Fail(403, "You do not have access to this page."))
			return
		}
		body, err := func() (n h.Node, err error) { defer try(&err); return view(c) }()
		if err != nil {
			a.errorPage(c, err)
			return
		}
		if c.wantPart != "" || c.form != nil && c.form.typing {
			a.writePart(c)
			return
		}
		status := 200
		if c.form != nil {
			status = c.form.status
			if !c.form.shown {
				body = h.Group(h.P(h.Class("error"), h.A("role", "alert"), c.form.summary()), body)
			}
		}
		a.write(c, status, c.title, body)
	})
	return r
}

// Files serves static files, usually from an embed.FS, below a path.
func (a *App) Files(prefix string, files fs.FS) {
	if !strings.HasPrefix(prefix, "/") || !strings.HasSuffix(prefix, "/") || len(prefix) < 3 {
		panic(`bothy: a files path must look like "/static/"`)
	}
	srv := http.StripPrefix(prefix, http.FileServerFS(files))
	a.mux.HandleFunc("GET "+prefix, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") { // Do not list folders.
			http.NotFound(w, r)
			return
		}
		srv.ServeHTTP(w, r)
	})
}

func (a *App) write(c *Ctx, status int, title string, body h.Node) {
	var nav, banner, menu h.Node
	if a.Nav != nil {
		nav = a.Nav(c)
	}
	var links []h.Node
	for _, r := range a.menu {
		if r.who.allows(c) {
			links = append(links, h.Li(ui.NavLink(c.Path(), r.path, r.title)))
		}
	}
	if links != nil {
		menu = h.Nav(h.A("aria-label", "Main"), h.Ul(links))
	}
	if c.User.ID != "" && a.hasAskHuman() {
		c.watch(approvalTopic(c.User.ID))
		if n := a.approvals.waiting(c.User.ID); n > 0 && c.r.URL.Path != approvalsPath {
			msg := "1 request waits for your decision."
			if n > 1 {
				msg = fmt.Sprintf("%d requests wait for your decision.", n)
			}
			banner = h.P(h.Class("banner"), h.A("role", "status"), msg+" ", h.Link(h.Href(approvalsPath), "Review"))
		}
	}
	doc := h.El("html", h.A("lang", "en"),
		h.El("head",
			h.El("meta", h.A("charset", "utf-8")),
			h.El("meta", h.A("name", "viewport"), h.A("content", "width=device-width, initial-scale=1")),
			h.El("title", title+" · "+a.cfg.Name),
			h.El("link", h.A("rel", "icon"), h.Href("/_bothy/icon.svg")),
			h.El("link", h.A("rel", "stylesheet"), h.Href("/_bothy/base.css")),
			h.If(a.hasRules, h.El("link", h.A("rel", "stylesheet"), h.Href("/_bothy/forms.css"))),
			h.If(a.Style != "", h.El("link", h.A("rel", "stylesheet"), h.Href("/_bothy/app.css"))),
			h.El("script", h.A("src", "/_bothy/live.js"), h.On("defer", true)),
			h.If(a.Script != "", h.El("script", h.A("src", "/_bothy/app.js"), h.On("defer", true)))),
		h.El("body", h.On("data-result", c.result != nil), h.A("data-live", a.liveToken(c)),
			h.Link(h.Class("skip"), h.Href("#main"), "Skip to the content"),
			h.Header(h.Class("top"), h.Link(h.Class("name"), h.Href("/"), a.cfg.Name), menu, h.Div(h.Class("tools"), nav)),
			banner, h.Main(h.ID("main"), h.A("tabindex", "-1"), body), c.toasts()))
	var b bytes.Buffer
	b.WriteString("<!doctype html>")
	doc.Render(&b)
	c.w.Header().Set("Content-Type", "text/html; charset=utf-8")
	c.w.Header().Set("Cache-Control", "no-store")
	c.w.WriteHeader(status)
	c.w.Write(b.Bytes())
}

func (a *App) writePart(c *Ctx) {
	if c.part == nil {
		http.Error(c.w, "This part does not exist.", 404)
		return
	}
	var b bytes.Buffer
	c.part.Render(&b)
	c.w.Header().Set("Content-Type", "text/html; charset=utf-8")
	c.w.Header().Set("Cache-Control", "no-store")
	c.w.Write(b.Bytes())
}

func (a *App) errorPage(c *Ctx, err error) {
	p := a.problem(c.r, err)
	a.write(c, p.Status, "Problem", h.Group(h.H1(http.StatusText(p.Status)), h.P(p.Message), h.P(h.Link(h.Href("/"), "Go to the start page"))))
}

// problem hides an internal error from the caller and puts it in the log.
func (a *App) problem(r *http.Request, err error) *Problem {
	var p *Problem
	if errors.As(err, &p) {
		return p
	}
	if p = dataProblem(err); p != nil {
		return p
	}
	id := rand.Text()[:8]
	a.Log.Error("request failed", "ref", id, "path", r.URL.Path, "error", err)
	return &Problem{Status: 500, Message: "Something went wrong. Reference: " + id}
}

func (a *App) hasAskHuman() bool {
	for _, x := range a.order {
		if x.askHuman {
			return true
		}
	}
	return false
}

// Handler returns the app as an http.Handler. Add all pages and actions first.
func (a *App) Handler() http.Handler {
	a.once.Do(a.build)
	return a.handler
}

func (a *App) build() {
	for table, owner := range a.owned {
		var n any
		if err := a.use(nil, false, func(q *sqlite.Conn) error {
			_, _, err := q.Run(fmt.Sprintf("select count(*) from %q where coalesce(%q, '') = ''", table, owner), nil, func(r sqlite.Row) error { n = r.Value(0); return nil })
			return err
		}); err == nil && n != int64(0) {
			a.Log.Warn("rows have no owner, so no user can see them", "table", table, "rows", n)
		}
	}
	a.db.lock()
	if a.hasAskHuman() {
		if a.Users == nil {
			at := ""
			for _, x := range a.order {
				if x.askHuman && at == "" {
					at = x.at
				}
			}
			mistakeAt(at, "bothy: AskHuman needs App.Users, because a person must sign in to decide")
		}
		a.building = true
		a.addApprovals()
		a.building = false
	}
	if a.SignInPath != "" {
		ok := false
		for _, p := range a.pages {
			ok = ok || p.Path == a.SignInPath && p.Who == Public.name
		}
		if !ok {
			mistakeAt("", "bothy: SignInPath must be a Public page")
		}
	}
	a.checkRefs()
	if a.views != nil {
		var err error
		if a.unchecked, err = a.checkViews(a.views); err != nil {
			mistakeAt("", err.Error())
		}
	}
	a.mux.HandleFunc("POST /do/{name}", a.serveForm)
	a.mux.HandleFunc("POST /api/{name}", a.serveAPI)
	a.mux.HandleFunc("GET /openapi.json", a.serveOpenAPI)
	a.mux.HandleFunc("POST /mcp", a.serveMCP)
	a.mux.HandleFunc("GET /_bothy/live", a.serveLive)
	rules := ""
	for _, x := range a.order {
		rules += x.showRules()
	}
	a.hasRules = rules != ""
	a.mux.HandleFunc("GET /_bothy/forms.css", asset("text/css; charset=utf-8", []byte(rules)))
	a.mux.HandleFunc("GET /_bothy/app.js", asset("text/javascript; charset=utf-8", []byte(a.Script)))
	a.mux.HandleFunc("GET /_bothy/app.css", asset("text/css; charset=utf-8", []byte(a.Style)))
	for name, typ := range map[string]string{"base.css": "text/css; charset=utf-8", "live.js": "text/javascript; charset=utf-8", "icon.svg": "image/svg+xml", "font.woff2": "font/woff2"} {
		b, err := assets.ReadFile("assets/" + name)
		if err != nil {
			panic(err)
		}
		a.mux.HandleFunc("GET /_bothy/"+name, asset(typ, b))
	}
	a.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { fmt.Fprintln(w, "ok") })
	a.handler = a.guard(a.mux)
}

func asset(typ string, body []byte) http.HandlerFunc {
	sum := sha256.Sum256(body)
	tag := `"` + hex.EncodeToString(sum[:8]) + `"`
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", tag)
		w.Header().Set("Cache-Control", "no-cache")
		if r.Header.Get("If-None-Match") == tag {
			w.WriteHeader(304)
			return
		}
		w.Header().Set("Content-Type", typ)
		w.Write(body)
	}
}

// guard runs the checks that apply to every request.
func (a *App) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("Content-Security-Policy", csp)
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("Referrer-Policy", "same-origin")
		hd.Set("Cross-Origin-Opener-Policy", "same-origin")
		hd.Set("Cross-Origin-Resource-Policy", "same-origin")
		if !isLocal(r.Host) {
			hd.Set("Strict-Transport-Security", "max-age=31536000")
		}
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				p := a.problem(r, fmt.Errorf("panic: %v", v))
				http.Error(w, p.Message, 500)
			}
		}()
		if r.URL.Path != "/healthz" && !a.hostOK(r.Host) {
			http.Error(w, "This host name is not permitted. Set BOTHY_HOSTS.", http.StatusMisdirectedRequest)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			if !sameOrigin(r) {
				http.Error(w, "A different site sent this request.", 403)
				return
			}
			if !a.limits.allow("all|"+a.clientIP(r), 120, 10*time.Second) {
				w.Header().Set("Retry-After", "10")
				http.Error(w, "Too many requests. Try again soon.", 429)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		}
		next.ServeHTTP(w, r)
	})
}

func sameOrigin(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "same-origin", "none":
		return true
	case "":
	default:
		return false
	}
	o := r.Header.Get("Origin")
	if o == "" {
		return true // Not a browser.
	}
	u, err := url.Parse(o)
	return err == nil && u.Host != "" && strings.EqualFold(u.Host, r.Host)
}

func hostName(host string) string {
	if n, _, err := net.SplitHostPort(host); err == nil {
		host = n
	}
	return strings.ToLower(strings.Trim(host, "[]"))
}

func isLocal(host string) bool {
	n := hostName(host)
	return n == "localhost" || n == "127.0.0.1" || n == "::1" || strings.HasSuffix(n, ".localhost")
}

func (a *App) hostOK(host string) bool {
	if len(a.cfg.Hosts) == 0 {
		// An app on the local address accepts local names only. This stops
		// DNS rebinding attacks on a development server.
		return !isLocal(a.cfg.Addr) || isLocal(host)
	}
	for _, n := range a.cfg.Hosts {
		if strings.EqualFold(n, hostName(host)) {
			return true
		}
	}
	return false
}

// openURL is the address to open in a browser. The listen address can have no
// host, such as ":8080", and "http://:8080" does not open.
func (a *App) openURL() string {
	host, port, err := net.SplitHostPort(a.cfg.Addr)
	if err != nil {
		return "http://" + a.cfg.Addr
	}
	if len(a.cfg.Hosts) > 0 {
		if a.cfg.TrustProxy { // The proxy gives HTTPS on the normal port.
			return "https://" + a.cfg.Hosts[0]
		}
		host = a.cfg.Hosts[0]
	} else if ip := net.ParseIP(host); host == "" || ip != nil && ip.IsUnspecified() {
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, port)
}

func (a *App) clientIP(r *http.Request) string {
	ip := r.RemoteAddr
	if n, _, err := net.SplitHostPort(ip); err == nil {
		ip = n
	}
	if a.cfg.TrustProxy {
		f := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		if last := strings.TrimSpace(f[len(f)-1]); net.ParseIP(last) != nil {
			ip = last
		}
	}
	if p := net.ParseIP(ip); p != nil && p.To4() == nil {
		return p.Mask(net.CIDRMask(64, 128)).String()
	}
	return ip
}

// Run starts the server and stops it cleanly on Ctrl+C or SIGTERM.
// "app describe" prints all pages and actions as JSON and stops.
func (a *App) Run() {
	hd := a.Handler()
	if describing() {
		defer os.RemoveAll(a.cfg.DataDir)
		e := json.NewEncoder(os.Stdout)
		e.SetIndent("", "  ")
		e.Encode(a.describe())
		return
	}
	if a.Start != nil {
		a.Start()
	}
	for _, j := range a.jobs {
		go j()
	}
	srv := &http.Server{Addr: a.cfg.Addr, Handler: hd, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 64 << 10}
	srv.RegisterOnShutdown(a.broker.close)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan struct{})
	go func() {
		defer close(done)
		<-ctx.Done()
		t, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(t)
	}()
	a.Log.Info("ready", "app", a.cfg.Name, "listen", a.cfg.Addr, "open", a.openURL())
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		a.Log.Error("server stopped", "error", err)
		os.Exit(1)
	}
	<-done
	a.Close()
}
