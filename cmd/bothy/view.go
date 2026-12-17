package main

import (
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// The code of a view: a table, three actions, two pages with templates, and
// a test. It follows the rules in AGENTS.md, so the result is the code that a
// careful person would write.

func (f *field) title() string {
	if f.label != "" {
		return f.label
	}
	return title(f.Name)
}

// labelField is the field that names a row in links and messages.
func labelField(s *sentence) *field {
	for _, f := range s.Fields {
		if (f.kind == "text" || f.kind == "email" || f.kind == "url") && f.showF.text == "" {
			return f
		}
	}
	return nil
}

type viewNames struct {
	one, list, item  string // trip, trips.html, trip.html
	id, change, file string // TripID, TripChange, trips.go
	fn, test         string // addTrips, trips_test.go
	noun             string // trip, in sentences
	dir              string // The folder of the templates.
}

func namesOf(s *sentence, dir string) viewNames {
	n := viewNames{one: s.Singular, list: s.Name + ".html", item: s.Singular + ".html",
		id: s.Type + "ID", change: s.Type + "Change", file: s.Name + ".go", fn: "add" + camel(s.Name),
		test: s.Name + "_test.go", noun: strings.ReplaceAll(s.Singular, "_", " "), dir: dir}
	if s.Singular == s.Name {
		n.item = s.Singular + "_one.html"
	}
	return n
}

func (p *plan) newView(s *sentence, edits map[string][]edit) error {
	a := p.app
	dir := a.templatesDir
	if dir == "" {
		dir = "views"
	}
	n := namesOf(s, dir)
	switch {
	case a.tables[s.Name].typ != "":
		return &planError{fmt.Sprintf("The app already has the table %s.", s.Name), "To add a field, use: bothy add field notes to " + s.Name}
	case a.names[s.Type] || a.names[n.id] || a.names[n.change]:
		return &planError{fmt.Sprintf("The app already has the name %s, %s or %s.", s.Type, n.id, n.change), "Use the clause singular to give the type a different name."}
	case a.names[n.fn]:
		return &planError{fmt.Sprintf("The app already has the function %s.", n.fn), ""}
	}
	for _, f := range []string{n.file, n.test, filepath.Join(dir, n.list), filepath.Join(dir, n.item)} {
		if _, err := os.Stat(filepath.Join(a.dir, f)); err == nil {
			return &planError{fmt.Sprintf("The file %s is already in the app.", f), ""}
		}
	}
	if err := p.refsOK(s.Fields, s.Name); err != nil {
		return err
	}
	if !a.users {
		return errNoUsers
	}
	if a.pages["/"+s.Name] {
		return &planError{fmt.Sprintf("The app already has the page /%s.", s.Name), ""}
	}
	if !a.accounts {
		p.Notes = append(p.Notes, "The app has its own sign-in, so the test uses tokens and does not open the pages. Open them in a browser to check them.")
	}

	add := func(path, src string, gofile bool) error {
		if gofile {
			b, err := format.Source([]byte(src))
			if err != nil {
				return fmt.Errorf("bothy made Go that does not compile in %s: %v\n%s", path, err, src)
			}
			src = string(b)
		}
		p.Files = append(p.Files, &fileWrite{Path: path, Change: "new", Content: src})
		return nil
	}
	if err := add(n.file, viewGo(s, n), true); err != nil {
		return err
	}
	add(filepath.Join(dir, n.list), listHTML(s, n), false)
	add(filepath.Join(dir, n.item), itemHTML(s, n), false)
	if err := add(n.test, viewTest(s, n, a), true); err != nil {
		return err
	}

	if a.run == nil {
		p.Notes = append(p.Notes, fmt.Sprintf("bothy cannot find %s.Run() in main. Add this line to main, before Run: %s(%s)", a.appVar, n.fn, a.appVar))
		return nil
	}
	start, indent := a.lineStart(a.mainFile, a.run.Pos())
	var lines strings.Builder
	if a.templatesDir == "" {
		embed := "views"
		if a.names[embed] {
			embed = "viewFiles"
		}
		if err := add("views.go", fmt.Sprintf("package main\n\nimport \"embed\"\n\n// %s holds the HTML templates. They are in the program, so the app stays one file.\n//\n//go:embed views\nvar %s embed.FS\n", embed, embed), true); err != nil {
			return err
		}
		fmt.Fprintf(&lines, "%s%s.Templates(%s, \"views\")\n", indent, a.appVar, embed)
	}
	fmt.Fprintf(&lines, "%s%s(%s)\n", indent, n.fn, a.appVar)
	edits[a.mainFile] = append(edits[a.mainFile], edit{off: start, text: lines.String()})
	path := strconv.Quote("/" + s.Name)
	switch {
	case a.menu != nil && len(a.menu.Elts) > 0:
		edits[a.menuFile] = append(edits[a.menuFile], edit{off: a.offset(a.menu.Rbrace), text: ", " + path})
	case a.menu != nil:
		edits[a.menuFile] = append(edits[a.menuFile], edit{off: a.offset(a.menu.Rbrace), text: path})
	default:
		edits[a.mainFile] = append(edits[a.mainFile], edit{off: start, text: fmt.Sprintf("%s%s.Menu = []string{%s}\n", indent, a.appVar, path)})
	}
	p.checkTest = "Test" + camel(s.Name)
	return nil
}

// say gives a Go expression for a message that names a row, such as
// "Added “" + r.Data.Name + "”."
func say(s *sentence, n viewNames, before, after string) string {
	if l := labelField(s); l != nil {
		return strconv.Quote(before+"“") + " + r.Data." + l.Go + " + " + strconv.Quote("”"+after)
	}
	return strconv.Quote(before+n.noun+" ") + " + r.ID + " + strconv.Quote(after)
}

// lowerCamel makes a name for a variable: old_trips becomes oldTrips.
func lowerCamel(name string) string {
	c := camel(name)
	return strings.ToLower(c[:1]) + c[1:]
}

func viewGo(s *sentence, n viewNames) string {
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	w("package main\n\nimport (\n\t\"bothy\"\n\t\"bothy/h\"\n\t\"bothy/ui\"\n)\n\n")
	w("// %s is one row of the table %s.\n", s.Type, s.Name)
	w("%s\n", structCode(s))
	w("// %s names one %s.\ntype %s struct {\n\tID string `max:\"40\"`\n}\n\n", n.id, n.noun, n.id)
	w("// %s is the input of change_%s: the ID and all fields.\ntype %s struct {\n\tID   string `max:\"40\"`\n\tData %s `inline:\"\"`\n}\n\n", n.change, n.one, n.change, s.Type)
	w("// %s declares the view %s: the table, its actions and its pages.\n// bothy wrote the first version from this sentence:\n//\n//\t%s\n", n.fn, s.Name, s.Sentence)
	w("func %s(app *bothy.App) *bothy.Table[%s] {\n", n.fn, s.Type)
	t := s.Name
	if t == "app" || t == "h" || t == "ui" || t == "bothy" {
		t = "rows"
	}
	w("\t%s := bothy.OpenTable[%s](app, %q)\n\n", t, s.Type, s.Name)

	// add
	w("\tbothy.Action(app, \"add_%s\", %q, %s,\n", n.one, "Add "+article(n.noun)+" "+n.noun+".", s.Policy)
	w("\t\tfunc(c *bothy.Ctx, in %s) (bothy.Row[%s], error) {\n", s.Type, s.Type)
	w("\t\t\tr, err := %s.Add(c, in)\n\t\t\tif err == nil {\n\t\t\t\tc.Toast(%s)\n\t\t\t}\n\t\t\treturn r, err\n\t\t})\n", t, say(s, n, "Added ", "."))
	// change
	w("\tbothy.Action(app, \"change_%s\", %q, %s,\n", n.one, "Change "+article(n.noun)+" "+n.noun+". Send all fields. An optional field that you leave out becomes empty.", s.Policy)
	w("\t\tfunc(c *bothy.Ctx, in %s) (bothy.Row[%s], error) {\n", n.change, s.Type)
	w("\t\t\tr, err := %s.Change(c, in.ID, func(v *%s) error {\n", t, s.Type)
	for _, f := range s.Fields {
		if f.kind != "owner" {
			w("\t\t\t\tv.%s = in.Data.%s\n", f.Go, f.Go)
		}
	}
	w("\t\t\t\treturn nil\n\t\t\t})\n\t\t\tif err == nil {\n\t\t\t\tc.Toast(%s)\n\t\t\t}\n\t\t\treturn r, err\n\t\t})\n", say(s, n, "Saved ", "."))
	// remove
	w("\tbothy.Action(app, \"remove_%s\", %q, %s,\n", n.one, "Remove "+article(n.noun)+" "+n.noun+".", s.Policy)
	w("\t\tfunc(c *bothy.Ctx, in %s) (bothy.Row[%s], error) {\n", n.id, s.Type)
	w("\t\t\tr, err := %s.Remove(c, in.ID)\n\t\t\tif err == nil {\n\t\t\t\tc.Toast(%s)\n\t\t\t\tc.GoTo(%q)\n\t\t\t}\n\t\t\treturn r, err\n\t\t},\n", t, say(s, n, "Removed ", "."), "/"+s.Name)
	w("\t\t// A program must ask a person first. The sentence names the %s, so the person knows what goes.\n", n.noun)
	w("\t\tbothy.AskHuman(func(c *bothy.Ctx, in %s) string {\n\t\t\tr, ok := %s.Get(c, in.ID)\n", n.id, t)
	w("\t\t\tif !ok {\n\t\t\t\treturn %q\n\t\t\t}\n\t\t\treturn %s\n\t\t}))\n\n", "Remove "+article(n.noun)+" "+n.noun+" that does not exist now.", say(s, n, "Remove the "+n.noun+" ", "."))

	// The list page.
	l := labelField(s)
	var search []string
	for _, f := range s.Fields {
		if f.counted() && f.kind != "secret" && f.kind != "owner" {
			search = append(search, strconv.Quote(f.Name))
		}
	}
	w("\tapp.Page(%q, %q, %s, func(c *bothy.Ctx) (h.Node, error) {\n", "/"+s.Name, s.Title, s.Policy)
	w("\t\treturn c.View(%q, %s.Grid(c, bothy.Grid[%s]{\n", n.list, t, s.Type)
	w("\t\t\tCaption: %q,\n", s.Title)
	if len(search) > 0 {
		w("\t\t\tSearch: []string{%s},\n", strings.Join(search, ", "))
	}
	if l != nil {
		w("\t\t\tSort: %q,\n", l.Name)
	} else {
		w("\t\t\tSort: \"-created\",\n")
	}
	w("\t\t\tColumns: []bothy.Column[%s]{\n", s.Type)
	if l == nil {
		w("\t\t\t\t{Title: %q, Cell: func(r bothy.Row[%s]) any { return h.Link(h.Href(%q+r.ID), \"Open\") }},\n", title(n.noun), s.Type, "/"+s.Name+"/")
	}
	cols := 0
	for _, f := range s.Fields {
		if f.kind == "owner" || f.kind == "long" || f.kind == "secret" || f.kind == "ref" || cols == 6 {
			continue
		}
		cols++
		sort := fmt.Sprintf("Sort: %q, ", f.Name)
		num := ""
		if f.numeric() {
			num = "Number: true, "
		}
		var cell string
		switch {
		case f == l:
			cell = fmt.Sprintf("h.Link(h.Href(%q+r.ID), r.Data.%s)", "/"+s.Name+"/", f.Go)
		case f.kind == "bool":
			cell = fmt.Sprintf("map[bool]string{true: \"Yes\", false: \"No\"}[r.Data.%s]", f.Go)
		case f.kind == "options":
			cell = fmt.Sprintf("ui.Badge(ui.Neutral, r.Data.%s)", f.Go)
		default:
			cell = "r.Data." + f.Go
		}
		w("\t\t\t\t{Title: %q, %s%sCell: func(r bothy.Row[%s]) any { return %s }},\n", f.title(), sort, num, s.Type, cell)
	}
	w("\t\t\t},\n")
	w("\t\t\tEmpty: ui.Empty(%q, %q),\n", "No "+strings.ToLower(s.Title)+" yet", "Use “Add "+n.noun+"” to make the first one.")
	w("\t\t}))\n\t})\n")

	// The page of one row.
	w("\tapp.Page(%q, %q, %s, func(c *bothy.Ctx) (h.Node, error) {\n", "/"+s.Name+"/{id}", title(n.noun), s.Policy)
	w("\t\tr, ok := %s.Get(c, c.Param(\"id\"))\n\t\tif !ok {\n\t\t\treturn nil, bothy.Fail(404, %q)\n\t\t}\n", t, "This "+n.noun+" does not exist.")
	if l != nil {
		w("\t\tc.Title(r.Data.%s)\n", l.Go)
	}
	w("\t\treturn c.View(%q, r)\n\t})\n", n.item)
	w("\treturn %s\n}\n", t)
	return b.String()
}

func listHTML(s *sentence, n viewNames) string {
	return fmt.Sprintf(`<div class="head">
	<h1>%s</h1>
	{{dialog "Add %s" "add_%s" (class "stack")}}
</div>

{{node .}}
`, s.Title, n.noun, n.one)
}

func itemHTML(s *sentence, n viewNames) string {
	l := labelField(s)
	heading := title(n.noun)
	if l != nil {
		heading = "{{.Data." + l.Go + "}}"
	}
	fills := []string{`(fix "id" .ID)`}
	for _, f := range s.Fields {
		if f.kind == "owner" {
			continue
		}
		v := ".Data." + f.Go
		if f.GoType != "string" {
			v = "(print " + v + ")"
		}
		fills = append(fills, fmt.Sprintf("(fill %q %s)", f.Name, v))
	}
	say := `(say "Remove this ` + n.noun + `? You cannot undo this.")`
	if l != nil {
		say = `(say (print "Remove “" .Data.` + l.Go + ` "”? You cannot undo this."))`
	}
	return fmt.Sprintf(`<p><a href="/%s">%s</a></p>

<div class="head">
	<h1>%s</h1>
	{{dialog "Remove" "remove_%s" (fix "id" .ID) (button "Remove %s") %s (class "danger")}}
</div>

<div class="card">
	{{form "change_%s"
		%s
		(button "Save changes")}}
</div>

<p class="quiet">Added {{time .Created}}</p>
`, s.Name, s.Title, heading, n.one, n.noun, say, n.one, strings.Join(fills, "\n\t\t"))
}

// testValue gives a Go value for a field that its checks accept. second
// gives a different value, for the change.
func testValue(f *field, second bool) string {
	str := func(a, b string) string {
		v := a
		if second {
			v = b
		}
		lo, _ := strconv.Atoi(f.min)
		hi, err := strconv.Atoi(f.max)
		for len(v) < lo {
			v += "x"
		}
		if err == nil && len(v) > hi {
			v = v[:hi]
		}
		return strconv.Quote(v)
	}
	// A number for the change is different from the one for the add, so the
	// test sees if the change saves it.
	num := func() string {
		v := f.min
		if v == "" {
			v = "1"
			if hi, err := strconv.ParseFloat(f.max, 64); err == nil && hi < 1 {
				v = f.max
			}
		}
		if second {
			lo, _ := strconv.ParseFloat(v, 64)
			hi, err := strconv.ParseFloat(f.max, 64)
			switch {
			case err != nil || lo+1 <= hi:
				v = strconv.FormatFloat(lo+1, 'f', -1, 64)
			case hi > lo:
				v = f.max
			}
		}
		return v
	}
	switch f.kind {
	case "long":
		return str("Some text", "Other text")
	case "secret":
		return str("secret-one", "secret-two")
	case "email":
		return str("ann@example.com", "ann@example.org")
	case "url":
		return str("https://example.com/one", "https://example.com/two")
	case "date":
		if second {
			return `"2027-02-28"`
		}
		return `"2027-01-31"`
	case "number", "decimal":
		return num()
	case "bool":
		return strconv.FormatBool(!second)
	case "options":
		if second {
			return strconv.Quote(f.options[len(f.options)-1])
		}
		return strconv.Quote(f.options[0])
	case "ref":
		return "parent" + camel(f.ref)
	}
	return str("First", "Second")
}

// visible tells if a field shows with these values. The API refuses a value
// for a field that does not show.
func visible(f *field, fields []*field, values map[string]string) bool {
	show := reflect.StructTag(f.Tag).Get("show")
	if show == "" {
		return true
	}
	name, want, _ := strings.Cut(show, "=")
	for _, g := range fields {
		if g.Name == name {
			v, _ := strconv.Unquote(values[name])
			if g.kind == "bool" {
				v = values[name]
			}
			return slices.Contains(strings.Split(want, "|"), v) && visible(g, fields, values)
		}
	}
	return false
}

func testBody(s *sentence, second bool) string {
	values := map[string]string{}
	for _, f := range s.Fields {
		values[f.Name] = testValue(f, second)
	}
	var b strings.Builder
	for _, f := range s.Fields {
		if f.kind == "owner" || !visible(f, s.Fields, values) {
			continue
		}
		fmt.Fprintf(&b, "%q: %s, ", f.Name, values[f.Name])
	}
	return strings.TrimSuffix(b.String(), ", ")
}

func viewTest(s *sentence, n viewNames, a *appCode) string {
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	pages := a.accounts && (s.Policy == "bothy.SignedIn" || s.Policy == `bothy.Role("admin")`)
	role := ""
	if r, ok := strings.CutPrefix(s.Policy, "bothy.Role("); ok {
		role = strings.TrimSuffix(r, ")")
	}
	imports := []string{"encoding/json", "fmt", "net/http", "net/http/httptest", "os", "strings", "testing"}
	if pages {
		imports = append(imports, "html", "io", "net/http/cookiejar", "net/url", "regexp")
	}
	slices.Sort(imports)
	w("package main\n\nimport (\n")
	for _, i := range imports {
		w("\t%q\n", i)
	}
	w("\n\t\"bothy\"\n)\n\n")

	w("// Test%s tests the view %s through its API and its pages. bothy wrote the\n// first version. Add your own rules, at the limit and one step after it.\n", camel(s.Name), s.Name)
	w("func Test%s(t *testing.T) {\n", camel(s.Name))
	w("\tapp := bothy.NewWith(bothy.Config{Name: \"Test\", DataDir: t.TempDir()})\n\tdefer app.Close()\n")
	if a.accounts {
		w("\taccounts := bothy.AddAccounts(app)\n")
	} else {
		w("\t// The app has its own sign-in. A remove needs Users, so the test sets it.\n")
		w("\tapp.Users = func(id string) (bothy.User, bool) { return bothy.User{ID: id}, id == \"ann\" || id == \"bob\" || id == \"carl\" }\n")
	}
	// The tables that the view links to, and the tables that they link to.
	var parents []string
	var visit func(fields []*field)
	seen := map[string]bool{s.Name: true, "accounts": true}
	visit = func(fields []*field) {
		for _, f := range fields {
			if f.ref == "" || seen[f.ref] {
				continue
			}
			seen[f.ref] = true
			parents = append(parents, f.ref)
		}
	}
	visit(s.Fields)
	for _, ref := range parents {
		w("\t%sTable := bothy.OpenTable[%s](app, %q)\n", lowerCamel(ref), a.tables[ref].typ, ref)
	}
	w("\t%s := %s(app)\n", s.Name, n.fn)
	w("\tapp.Templates(os.DirFS(\".\"), %q)\n\n", n.dir)

	// People. With accounts, they are real rows, because an owner links to them.
	if a.accounts {
		w("\tann := %sPerson(t, accounts, \"ann\", %v)\n", s.Name, role == `"admin"`)
		if s.Owned {
			w("\tbob := %sPerson(t, accounts, \"bob\", %v)\n", s.Name, role == `"admin"`)
		}
		if role != "" {
			w("\tcarl := %sPerson(t, accounts, \"carl\", false)\n", s.Name)
		}
	} else {
		w("\tann, bob, carl := \"ann\", \"bob\", \"carl\"\n\t_, _ = bob, carl\n")
	}
	roles := ""
	if role != "" {
		roles = ", Roles: []string{" + role + "}"
	}
	w("\tapp.Tokens = func(token string) (bothy.User, bool) {\n\t\tswitch token {\n")
	w("\t\tcase \"ann\":\n\t\t\treturn bothy.User{ID: ann%s}, true\n", roles)
	if s.Owned || !a.accounts {
		w("\t\tcase \"bob\":\n\t\t\treturn bothy.User{ID: bob%s}, true\n", roles)
	}
	if role != "" {
		w("\t\tcase \"carl\":\n\t\t\treturn bothy.User{ID: carl}, true\n")
	}
	w("\t\t}\n\t\treturn bothy.User{}, false\n\t}\n")
	w("\tserver := httptest.NewServer(app.Handler())\n\tdefer server.Close()\n")
	for _, ref := range parents {
		w("\tparentRow%s, err := %sTable.Add(nil, %s{})\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n\tparent%s := parentRow%s.ID\n", camel(ref), lowerCamel(ref), a.tables[ref].typ, camel(ref), camel(ref))
	}
	w("\n\tadd := map[string]any{%s}\n", testBody(s, false))
	w("\tif code, res := %sCall(t, server.URL, \"\", \"add_%s\", add); code != 401 {\n\t\tt.Errorf(\"a program without a token: %%d %%v, want 401\", code, res)\n\t}\n", s.Name, n.one)
	if role != "" {
		w("\tif code, res := %sCall(t, server.URL, \"carl\", \"add_%s\", add); code != 403 {\n\t\tt.Errorf(\"a person without the role: %%d %%v, want 403\", code, res)\n\t}\n", s.Name, n.one)
	}
	w("\tcode, res := %sCall(t, server.URL, \"ann\", \"add_%s\", add)\n\tif code != 200 {\n\t\tt.Fatalf(\"add_%s: %%d %%v\", code, res)\n\t}\n\tid, _ := res[\"id\"].(string)\n\n", s.Name, n.one, n.one)

	w("\tchange := map[string]any{\"id\": id, %s}\n", testBody(s, true))
	l := labelField(s)
	if s.Owned {
		w("\tif code, res := %sCall(t, server.URL, \"bob\", \"change_%s\", change); code == 200 {\n\t\tt.Errorf(\"bob changed the %s of ann: %%v\", res)\n\t}\n", s.Name, n.one, n.noun)
	}
	w("\tif code, res := %sCall(t, server.URL, \"ann\", \"change_%s\", change); code != 200 {\n\t\tt.Fatalf(\"change_%s: %%d %%v\", code, res)\n\t}\n", s.Name, n.one, n.one)
	// Each field that the change sent is in the table now.
	w("\tr, _ := %s.Get(nil, id)\n", s.Name)
	second := map[string]string{}
	for _, f := range s.Fields {
		second[f.Name] = testValue(f, true)
	}
	for _, f := range s.Fields {
		if f.kind != "owner" && visible(f, s.Fields, second) {
			w("\t%sSaved(t, %q, r.Data.%s, change[%q])\n", s.Name, f.Name, f.Go, f.Name)
		}
	}
	w("\n\t// A program must ask a person before it removes a %s. Nothing changes until then.\n", n.noun)
	w("\tif code, res := %sCall(t, server.URL, \"ann\", \"remove_%s\", map[string]any{\"id\": id}); code != 202 {\n\t\tt.Errorf(\"remove_%s: %%d %%v, want 202\", code, res)\n\t}\n", s.Name, n.one, n.one)
	w("\tif %s.Count(nil, \"id = ?\", id) != 1 {\n\t\tt.Error(\"the %s went before a person approved\")\n\t}\n", s.Name, n.noun)

	if pages {
		w("\n\t// The pages, as a person who signs in sees them.\n")
		w("\tclient := %sSignIn(t, server.URL, \"ann\")\n", s.Name)
		w("\tfor _, path := range []string{%q, %q + id} {\n", "/"+s.Name, "/"+s.Name+"/")
		w("\t\tres, err := client.Get(server.URL + path)\n\t\tif err != nil {\n\t\t\tt.Fatal(err)\n\t\t}\n")
		w("\t\tpage, _ := io.ReadAll(res.Body)\n\t\tres.Body.Close()\n")
		w("\t\tif res.StatusCode != 200 {\n\t\t\tt.Errorf(\"%%s: status %%d. The log above has the reason.\", path, res.StatusCode)\n\t\t}\n")
		if l != nil {
			w("\t\tif !strings.Contains(string(page), html.EscapeString(change[%q].(string))) {\n\t\t\tt.Errorf(\"%%s does not show the %s\", path)\n\t\t}\n", l.Name, n.noun)
		} else {
			w("\t\tif !strings.Contains(string(page), id) {\n\t\t\tt.Errorf(\"%%s does not show the %s\", path)\n\t\t}\n", n.noun)
		}
		w("\t}\n")
	} else {
		w("\n\t// bothy cannot open the pages in this test: a person cannot sign in with this policy or without accounts.\n")
	}
	w("}\n\n")

	// Helpers.
	w("// %sSaved checks that a field has the value that the change sent.\n", s.Name)
	w("func %sSaved(t *testing.T, field string, got, want any) {\n\tt.Helper()\n", s.Name)
	w("\tif fmt.Sprint(got) != fmt.Sprint(want) {\n\t\tt.Errorf(\"change_%s did not save %%s: %%v, want %%v\", field, got, want)\n\t}\n}\n\n", n.one)
	w("// %sCall calls an action through the JSON API, as a program does.\n", s.Name)
	w("func %sCall(t *testing.T, base, token, action string, in map[string]any) (int, map[string]any) {\n\tt.Helper()\n", s.Name)
	w("\tbody, _ := json.Marshal(in)\n\treq, _ := http.NewRequest(\"POST\", base+\"/api/\"+action, strings.NewReader(string(body)))\n")
	w("\treq.Header.Set(\"Content-Type\", \"application/json\")\n\tif token != \"\" {\n\t\treq.Header.Set(\"Authorization\", \"Bearer \"+token)\n\t}\n")
	w("\tres, err := http.DefaultClient.Do(req)\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n\tdefer res.Body.Close()\n")
	w("\tvar out map[string]any\n\tjson.NewDecoder(res.Body).Decode(&out)\n\tif r, ok := out[\"result\"].(map[string]any); ok {\n\t\treturn res.StatusCode, r\n\t}\n\treturn res.StatusCode, out\n}\n")
	if a.accounts {
		w("\n// %sPerson makes an account with the password \"password-for-tests\", and gives its ID.\n", s.Name)
		w("func %sPerson(t *testing.T, accounts *bothy.Accounts, name string, admin bool) string {\n\tt.Helper()\n", s.Name)
		w("\tr, err := accounts.People.Add(nil, bothy.Account{Name: name, Admin: admin, Password: bothy.HashPassword(\"password-for-tests\"), Session: name})\n")
		w("\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n\treturn r.ID\n}\n")
	}
	if pages {
		w("\nvar %sHidden = regexp.MustCompile(`<input type=\"hidden\" name=\"([^\"]+)\" value=\"([^\"]*)\"`)\n", s.Name)
		w("\n// %sSignIn signs in with the form of the app, as a person does, and gives a\n// client with the session.\n", s.Name)
		w("func %sSignIn(t *testing.T, base, name string) *http.Client {\n\tt.Helper()\n", s.Name)
		w("\tjar, _ := cookiejar.New(nil)\n\tclient := &http.Client{Jar: jar}\n")
		w("\tres, err := client.Get(base + \"/sign-in\")\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n\tpage, _ := io.ReadAll(res.Body)\n\tres.Body.Close()\n")
		w("\tform := url.Values{\"name\": {name}, \"password\": {\"password-for-tests\"}}\n")
		w("\tfor _, m := range %sHidden.FindAllStringSubmatch(string(page), -1) {\n\t\tform.Set(html.UnescapeString(m[1]), html.UnescapeString(m[2]))\n\t}\n", s.Name)
		w("\treq, _ := http.NewRequest(\"POST\", base+\"/do/sign_in\", strings.NewReader(form.Encode()))\n")
		w("\treq.Header.Set(\"Content-Type\", \"application/x-www-form-urlencoded\")\n\treq.Header.Set(\"Origin\", base)\n")
		w("\tif res, err = client.Do(req); err != nil {\n\t\tt.Fatal(err)\n\t}\n\tres.Body.Close()\n")
		w("\tif u, _ := url.Parse(base); len(jar.Cookies(u)) == 0 {\n\t\tt.Fatalf(\"%%s cannot sign in: %%d\", name, res.StatusCode)\n\t}\n\treturn client\n}\n")
	}
	return b.String()
}
