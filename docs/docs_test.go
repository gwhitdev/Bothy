package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"bothy"
	"bothy/sqlite"
)

func TestMain(m *testing.M) {
	load()
	os.Exit(m.Run())
}

func source(t *testing.T, name string) string {
	b, err := files.ReadFile(name + ".md")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestEachPageIsInTheMenu(t *testing.T) {
	all, _ := files.ReadDir(".")
	for _, f := range all {
		n := strings.TrimSuffix(f.Name(), ".md")
		if _, ok := pages[n]; !ok && n != "documentation" {
			t.Errorf("%s is not in documentation.md", f.Name())
		}
	}
}

func TestContents(t *testing.T) {
	for _, n := range order {
		if md := source(t, n); withContents(md) != md {
			t.Errorf("%s.md: run go run ./docs contents", n)
		}
	}
}

func TestLinks(t *testing.T) {
	link := regexp.MustCompile(`\]\(([^)]+)\)`)
	for _, n := range order {
		seen := map[string]bool{}
		for _, s := range pages[n].Sections {
			if seen[s.Slug] {
				t.Errorf("%s.md has two headings %q", n, s.Title)
			}
			seen[s.Slug] = true
		}
		text := regexp.MustCompile("(?s)```.*?```|`[^`\n]+`").ReplaceAllString(source(t, n), "code")
		for _, m := range link.FindAllStringSubmatch(text, -1) {
			if strings.HasPrefix(m[1], "https://") {
				continue
			}
			to, anchor, _ := strings.Cut(m[1], "#")
			if to == "" {
				to = n + ".md"
			}
			p, ok := pages[strings.TrimSuffix(to, ".md")]
			if !ok {
				t.Errorf("%s.md links to %s", n, m[1])
			}
			found := anchor == ""
			for _, s := range p.Sections {
				found = found || s.Slug == anchor
			}
			if !found {
				t.Errorf("%s.md links to a heading that does not exist: %s", n, m[1])
			}
		}
	}
}

// prelude has the names that a short sample can use.
var prelude = map[string]string{
	"Trip":  "type Trip struct { Name, Hut, Leaves, Status string }",
	"Kit":   "type Kit struct { Item, Trip string; Weight int `name:\"weight_g\"`; Packed bool }",
	"app":   "var app *bothy.App",
	"files": "var files fs.FS",
	"trips": "var trips *bothy.Table[Trip]",
	"kit":   "var kit *bothy.Table[Kit]",
	// Handles of actions, for samples that show a form.
	"NewTrip":     "type NewTrip struct { Name, Leaves string }",
	"addTripFunc": "func addTripFunc(c *bothy.Ctx, in NewTrip) (bothy.Row[Trip], error) { return bothy.Row[Trip]{}, nil }",
	"addTrip":     "var addTrip *bothy.Act[NewTrip, bothy.Row[Trip]]",
	"packItem":    "var packItem *bothy.Act[Kit, bothy.Row[Kit]]",
	// Handles of pages.
	"TripRef":  "type TripRef struct { ID string }",
	"tripPage": "var tripPage *bothy.RouteFor[TripRef]",
	"home":     "var home *bothy.Route",
	"about":    "var about *bothy.Route",
	"report":   "var report *bothy.Template",
	// Subjects in other files, for a sample of main.go.
	"Kits":        "type Kits struct{ List *bothy.Route }",
	"addKit":      "func addKit(app *bothy.App, trips *bothy.Managed[Trip]) *Kits { return nil }",
	"addOverview": "func addOverview(app *bothy.App, trips *bothy.Managed[Trip], kit *Kits) *bothy.Route { return nil }",
}
var imports = map[string]string{"bothy": "bothy", "h": "bothy/h", "ui": "bothy/ui", "fmt": "fmt", "os": "os", "io": "io", "http": "net/http",
	"slog": "log/slog", "embed": "embed", "fs": "io/fs", "slices": "slices", "strings": "strings", "time": "time"}

// TestSamples compiles each Go sample. A sample is a full program, some
// declarations, some statements or one expression.
func TestSamples(t *testing.T) {
	tmp, err := os.MkdirTemp(".", "zz_samples")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmp)
	count, last := 0, ""
	for _, n := range order {
		for i, m := range regexp.MustCompile("(?s)```go\n(.*?)```").FindAllStringSubmatch(source(t, n), -1) {
			count++
			dir := filepath.Join(tmp, strings.ReplaceAll(n, "-", "_")+strconv.Itoa(i))
			code, file := m[1], "main.go"
			if strings.HasPrefix(code, "package ") {
				if strings.Contains(code, "func Test") {
					dir, file = last, "main_test.go"
				}
				last = dir
			} else {
				code = wrap(code)
			}
			os.MkdirAll(dir, 0o755)
			if strings.Contains(code, "go:embed views") {
				os.MkdirAll(filepath.Join(dir, "views"), 0o755)
				os.WriteFile(filepath.Join(dir, "views", "a.html"), nil, 0o644)
			}
			os.WriteFile(filepath.Join(dir, file), []byte(code), 0o644)
		}
	}
	if count < 60 {
		t.Errorf("only %d samples", count)
	}
	out, err := exec.Command("go", "test", "./"+tmp+"/...").CombinedOutput()
	if err != nil {
		t.Errorf("%s", out)
	}
	t.Logf("%d samples are correct", count)
}

func wrap(code string) string {
	body := code
	f, err := parser.ParseFile(token.NewFileSet(), "", "package p\n"+code, 0)
	if err != nil { // Statements, or one expression.
		if _, err := parser.ParseExpr(code); err == nil && !strings.HasPrefix(code, "app.") && !strings.HasPrefix(code, "bothy.Action") {
			body = "func sample(c *bothy.Ctx, id string) {\n_ = " + code + "}\n"
		} else {
			uses := ""
			for _, m := range regexp.MustCompile(`(?m)^(\w+)(?:, (\w+))? :=`).FindAllStringSubmatch(code, -1) {
				for _, v := range m[1:] {
					if v != "" {
						uses += "_ = " + v + "\n"
					}
				}
			}
			body = "func sample(c *bothy.Ctx, id string) {\n" + code + uses + "}\n"
		}
	} else {
		for _, d := range f.Decls { // The sample has its own version of a type.
			if g, ok := d.(*ast.GenDecl); ok {
				for _, s := range g.Specs {
					if ts, ok := s.(*ast.TypeSpec); ok && prelude[ts.Name.Name] != "" {
						defer func(n, old string) { prelude[n] = old }(ts.Name.Name, prelude[ts.Name.Name])
						prelude[ts.Name.Name] = ""
					}
				}
			}
		}
	}
	for n, d := range prelude {
		if n == "files" && strings.Contains(code, "var files ") {
			continue
		}
		body += d + "\n"
	}
	head := "package main\n"
	for n, path := range imports {
		if regexp.MustCompile(`(^|[^\w."])` + n + `\.[A-Z]`).MatchString(body) {
			head += "import " + strconv.Quote(path) + "\n"
		}
	}
	return head + body + "func main() {}\n"
}

func TestWebsite(t *testing.T) {
	app := bothy.NewWith(bothy.Config{Name: "Docs", DataDir: t.TempDir()})
	defer app.Close()
	setup(app)
	index(app)
	s := httptest.NewServer(app.Handler())
	defer s.Close()
	get := func(path string) (int, string) {
		r, err := http.Get(s.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(b)
	}
	for _, n := range append([]string{"", "search"}, order...) {
		if code, body := get("/" + n); code != 200 || strings.Contains(body, "```") || strings.Contains(body, ".md\"") {
			t.Errorf("/%s: %d", n, code)
		}
	}
	for q, page := range map[string]string{"inject": "/protections#sql-injection", "backup": "/database#backups", "approval": "/agents#human-approval"} {
		if _, body := get("/search?q=" + q); !strings.Contains(body, page) {
			t.Errorf("the search for %q does not find %s", q, page)
		}
	}
	for _, q := range []string{`"`, "a OR", "NEAR(", "*", "<script>alert(1)</script>"} {
		if code, body := get("/search?q=" + url.QueryEscape(q)); code != 200 || strings.Contains(body, "<script>alert") {
			t.Errorf("search %q: %d", q, code)
		}
	}
	if code, _ := get("/nothing"); code != 404 {
		t.Error("a page that does not exist:", code)
	}
}

// TestSQLSamples runs the SQL scripts of the documentation on a real database.
func TestSQLSamples(t *testing.T) {
	dir := t.TempDir()
	script := func(page, name string) string {
		m := regexp.MustCompile("(?s)app.Migrate\\(\"" + name + "\", [`\"](.*?)[`\"]\\)\n").FindStringSubmatch(source(t, page))
		if m == nil {
			t.Fatal("no script", name)
		}
		return m[1]
	}
	app := bothy.NewWith(bothy.Config{DataDir: dir})
	type trip struct{ Name, Notes, Leaves, Status string }
	trips := bothy.OpenTable[trip](app, "trips")
	old, _ := trips.Add(nil, trip{Name: "Ogwen", Notes: "winter skills", Status: "Booked"})
	type kitText struct{ Item, Weight string }
	bothy.OpenTable[kitText](app, "kit").Add(nil, kitText{"Stove", "420"})
	app.Close()

	db, err := sqlite.Open(filepath.Join(dir, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	run := func(sql string) {
		if err := db.Script(sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	run(script("migrations", "booked view"))
	run(script("search", "trip search"))
	run("alter table kit add column grams integer not null default 0")
	run(script("migrations", "weight to grams"))
	got := ""
	db.Run("select name || ' ' || (select grams from kit) from booked", nil, func(r sqlite.Row) error { got = r.Value(0).(string); return nil })
	if got != "Ogwen 420" {
		t.Error(got)
	}
	db.Close()

	app = bothy.NewWith(bothy.Config{DataDir: dir})
	defer app.Close()
	trips = bothy.OpenTable[trip](app, "trips") // The triggers must also work in the app.
	count := func(word string) (n int) {
		app.Do(func(c *bothy.Ctx) error {
			n, _ = bothy.One[int](c, "select count(*) from trip_search where trip_search match ?", word)
			return nil
		})
		return n
	}
	if count("winter") != 1 {
		t.Error("the search does not find an old row")
	}
	if _, err := trips.Change(nil, old.ID, func(v *trip) error { v.Notes = "summer"; return nil }); err != nil {
		t.Error(err)
	}
	if count("winter") != 0 || count("summer") != 1 {
		t.Error("the search is old after a change")
	}
	if _, err := trips.Remove(nil, old.ID); err != nil || count("summer") != 0 {
		t.Error("the search is old after a removal", err)
	}
}

// TestTemplateSamples reads each HTML sample as a template of an app.
func TestTemplateSamples(t *testing.T) {
	app := bothy.NewWith(bothy.Config{DataDir: t.TempDir()})
	defer app.Close()
	app.Funcs = map[string]any{"kilograms": func(int) string { return "" }}
	n := 0
	for _, m := range regexp.MustCompile("(?s)```html\n(.*?)```").FindAllStringSubmatch(source(t, "templates"), -1) {
		n++
		func() {
			defer func() {
				if v := recover(); v != nil {
					t.Errorf("%v in:\n%s", v, m[1])
				}
			}()
			app.Templates(fstest.MapFS{"a.html": {Data: []byte(m[1])}}, ".")
		}()
	}
	if n < 8 {
		t.Error("only", n, "samples")
	}
}
