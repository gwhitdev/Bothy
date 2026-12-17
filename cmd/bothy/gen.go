package main

import (
	"bufio"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// The code of a page, an action, a job, a migration, accounts and an app.
// Each is a function in a file of its own, with one call in main, so a
// person can find it, change it and remove it.

var notWord = regexp.MustCompile(`[^a-z0-9]+`)

// slug makes a part of a Go name from a name or a path: "old ideas" and
// /old-ideas both become old_ideas, and / becomes home.
func slug(s string) string {
	s = strings.Trim(notWord.ReplaceAllString(strings.ToLower(s), "_"), "_")
	if s == "" {
		return "home"
	}
	if s[0] >= '0' && s[0] <= '9' {
		s = "n" + s
	}
	return s
}

// goFile formats Go, or says which file bothy made wrong.
func goFile(path, src string) (*fileWrite, error) {
	b, err := format.Source([]byte(src))
	if err != nil {
		return nil, fmt.Errorf("bothy made Go that does not compile in %s: %v\n%s", path, err, src)
	}
	return &fileWrite{Path: path, Change: "new", Content: string(b)}, nil
}

// newCode adds a file with one function, and a call to it before app.Run().
func (p *plan) newCode(file, fn, src string, edits map[string][]edit) error {
	a := p.app
	if a.names[fn] {
		return &planError{fmt.Sprintf("The app already has the function %s.", fn), ""}
	}
	if _, err := os.Stat(filepath.Join(a.dir, file)); err == nil {
		return &planError{fmt.Sprintf("The file %s is already in the app.", file), ""}
	}
	f, err := goFile(file, src)
	if err != nil {
		return err
	}
	p.Files = append(p.Files, f)
	call := fmt.Sprintf("%s(%s)", fn, a.appVar)
	if a.run == nil {
		p.Notes = append(p.Notes, fmt.Sprintf("bothy cannot find %s.Run() in main. Add this line to main, before Run: %s", a.appVar, call))
		return nil
	}
	start, indent := a.lineStart(a.mainFile, a.run.Pos())
	edits[a.mainFile] = append(edits[a.mainFile], edit{off: start, text: indent + call + "\n"})
	return nil
}

// addToMenu puts a path in app.Menu.
func (p *plan) addToMenu(path string, edits map[string][]edit) {
	a := p.app
	q := strconv.Quote(path)
	switch {
	case a.run == nil:
	case a.menu != nil && len(a.menu.Elts) > 0:
		edits[a.menuFile] = append(edits[a.menuFile], edit{off: a.offset(a.menu.Rbrace), text: ", " + q})
	case a.menu != nil:
		edits[a.menuFile] = append(edits[a.menuFile], edit{off: a.offset(a.menu.Rbrace), text: q})
	default:
		start, indent := a.lineStart(a.mainFile, a.run.Pos())
		edits[a.mainFile] = append(edits[a.mainFile], edit{off: start, text: fmt.Sprintf("%s%s.Menu = []string{%s}\n", indent, a.appVar, q)})
	}
}

func header(fn, what string, s *sentence) string {
	return fmt.Sprintf("// %s declares %s. bothy wrote the first version from this sentence:\n//\n//\t%s\n", fn, what, s.Sentence)
}

func (p *plan) newPage(s *sentence, edits map[string][]edit) error {
	if p.app.pages[s.Name] {
		return &planError{fmt.Sprintf("The app already has the page %s.", s.Name), ""}
	}
	if s.Policy == "" {
		s.Policy = "bothy.SignedIn"
	}
	if s.Policy != "bothy.Public" && !p.app.users {
		p.Notes = append(p.Notes, "The app has no accounts, so nobody can sign in to see this page. Use \"for everyone\", or run: bothy create accounts")
	}
	name := slug(s.Name)
	fn := "addPage" + camel(name)
	var params []string
	for _, m := range regexp.MustCompile(`\{([a-z0-9_]+)\}`).FindAllStringSubmatch(s.Name, -1) {
		label := title(m[1])
		if m[1] == "id" {
			label = "ID"
		}
		params = append(params, fmt.Sprintf("h.P(%q, c.Param(%q))", label+": ", m[1]))
	}
	body := strings.Join(append([]string{fmt.Sprintf("ui.Head(%q)", s.Title)}, append(params, `h.P("Write the content of this page.")`)...), ",\n\t\t\t")
	src := "package main\n\nimport (\n\t\"bothy\"\n\t\"bothy/h\"\n\t\"bothy/ui\"\n)\n\n" + header(fn, "the page "+s.Name, s) +
		fmt.Sprintf("func %s(app *bothy.App) {\n\tapp.Page(%q, %q, %s, func(c *bothy.Ctx) (h.Node, error) {\n\t\treturn h.Group(\n\t\t\t%s,\n\t\t), nil\n\t})\n}\n",
			fn, s.Name, s.Title, s.Policy, body)
	if err := p.newCode("page_"+name+".go", fn, src, edits); err != nil {
		return err
	}
	if len(params) == 0 {
		p.addToMenu(s.Name, edits)
	} else {
		p.Notes = append(p.Notes, "The path has a part that changes, so the page is not in the menu. Link to it from a different page.")
	}
	return nil
}

func (p *plan) newAction(s *sentence, edits map[string][]edit) error {
	a := p.app
	if s.Policy == "" {
		s.Policy = "bothy.SignedIn"
	}
	if s.AskHuman && !a.users {
		return errNoUsers
	}
	if err := p.refsOK(s.Fields, ""); err != nil {
		return err
	}
	in, fn := camel(s.Name), "add"+camel(s.Name)
	if a.names[in] {
		in += "Input"
	}
	if a.names[in] {
		return &planError{fmt.Sprintf("The app already has the name %s.", in), ""}
	}
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	w("package main\n\nimport \"bothy\"\n\n")
	w("// %s is the input of the action %s.\ntype %s struct {\n", in, s.Name, in)
	for _, f := range s.Fields {
		w("\t%s\n", fieldLine(f))
	}
	w("}\n\n%s", header(fn, "the action "+s.Name, s))
	w("func %s(app *bothy.App) {\n\tbothy.Action(app, %q, %q, %s,\n", fn, s.Name, title(s.Name)+".", s.Policy)
	w("\t\tfunc(c *bothy.Ctx, in %s) (struct{}, error) {\n", in)
	w("\t\t\t// Write the work of the action here. It runs in one transaction: if it\n\t\t\t// returns an error, each change goes back. Until then, it says so.\n")
	w("\t\t\treturn struct{}{}, bothy.Fail(501, %q)\n\t\t}", "The action "+s.Name+" is not written yet.")
	if s.AskHuman {
		w(",\n\t\t// A program must ask a person first. Name the item in this sentence, so the\n\t\t// person knows exactly what changes.\n")
		w("\t\tbothy.AskHuman(func(c *bothy.Ctx, in %s) string {\n\t\t\treturn %q\n\t\t})", in, title(s.Name)+"?")
	}
	w(")\n}\n")
	p.Notes = append(p.Notes, fmt.Sprintf("The action answers 501 until you write its work in %s. Forms, the API and MCP show it now.", "action_"+s.Name+".go"))
	if s.AskHuman {
		p.Notes = append(p.Notes, "Change the sentence of AskHuman so that it names the item. A person reads only that sentence before they approve.")
	}
	return p.newCode("action_"+s.Name+".go", fn, b.String(), edits)
}

func (p *plan) newJob(s *sentence, edits map[string][]edit) error {
	if p.app.jobs[s.Name] {
		return &planError{fmt.Sprintf("The app already has the job %q.", s.Name), ""}
	}
	name := slug(s.Name)
	fn := "addJob" + camel(name)
	src := "package main\n\nimport (\n\t\"time\"\n\n\t\"bothy\"\n)\n\n" + header(fn, fmt.Sprintf("the job %q", s.Name), s) +
		fmt.Sprintf("func %s(app *bothy.App) {\n\tapp.Every(%s, %q, func(c *bothy.Ctx) error {\n", fn, s.Every, s.Name) +
		"\t\t// Write the work here. The job runs when the app starts, then after each\n" +
		"\t\t// period. A run is one transaction: if it returns an error, its changes go\n" +
		"\t\t// back. Call a different server before the first use of the database.\n" +
		"\t\treturn nil\n\t})\n}\n"
	return p.newCode("job_"+name+".go", fn, src, edits)
}

func (p *plan) newMigration(s *sentence, edits map[string][]edit) error {
	if p.app.migrations[s.Name] {
		return &planError{fmt.Sprintf("The app already has the migration %q.", s.Name), "Give the new script a new name. Do not change a script that ran."}
	}
	sql := s.SQL
	if s.File != "" {
		b, err := os.ReadFile(s.File)
		if err != nil {
			return &planError{fmt.Sprintf("bothy cannot read %s.", s.File), err.Error()}
		}
		sql = string(b)
	}
	sql = strings.TrimSpace(sql)
	var b strings.Builder
	sc := bufio.NewScanner(strings.NewReader(sql))
	for sc.Scan() {
		b.WriteString("\t\t" + strings.TrimSpace(sc.Text()) + "\n")
	}
	lit := "`\n" + b.String() + "\t`"
	if strings.ContainsRune(sql, '`') {
		lit = strconv.Quote(sql)
	}
	name := slug(s.Name)
	fn := "addMigration" + camel(name)
	src := "package main\n\nimport \"bothy\"\n\n" + header(fn, fmt.Sprintf("the migration %q", s.Name), s) +
		fmt.Sprintf("//\n// Bothy runs it one time for each database, by its name. Do not change it\n// after it runs: add a new migration.\nfunc %s(app *bothy.App) {\n\tapp.Migrate(%q, %s)\n}\n", fn, s.Name, lit)
	p.Notes = append(p.Notes, "The checks run the script on an empty database. Make a backup before the app runs it on real data.")
	return p.newCode("migration_"+name+".go", fn, src, edits)
}

func (p *plan) newAccounts(edits map[string][]edit) error {
	a := p.app
	switch {
	case a.accounts:
		return &planError{"The app already has accounts.", ""}
	case a.users:
		return &planError{"The app sets app.Users itself, so it has its own sign-in.", "Remove it first if you want the accounts of Bothy."}
	case a.newStmt == nil:
		return &planError{"bothy cannot find bothy.New in main.", ""}
	}
	for _, path := range []string{"/sign-in", "/account", "/people"} {
		if a.pages[path] {
			return &planError{fmt.Sprintf("The app already has the page %s, and accounts need it.", path), ""}
		}
	}
	_, indent := a.lineStart(a.mainFile, a.newStmt.Pos())
	end := a.offset(a.newStmt.End())
	for end < len(a.src[a.mainFile]) && a.src[a.mainFile][end] != '\n' {
		end++
	}
	pkg := bothyName(a.files[a.mainFile])
	edits[a.mainFile] = append(edits[a.mainFile], edit{off: end + 1, text: fmt.Sprintf("%s%s.AddAccounts(%s)\n", indent, pkg, a.appVar)})
	p.Notes = append(p.Notes,
		"The app gets the pages /sign-in, /account, and /people for admins, and API tokens.",
		"On the first start, the app makes the account admin and prints its password one time. Change it on the account page.")
	return nil
}

// newApp makes a folder with a small app. It must be in the Bothy module now.
func newApp(s *sentence, dir string) (*plan, error) {
	target := filepath.Join(dir, s.Name)
	if _, err := os.Stat(target); err == nil {
		return nil, &planError{fmt.Sprintf("The folder %s is already there.", target), "Use a different name, or --in a different folder."}
	}
	if !inBothy(dir) {
		return nil, &planError{"An app must be in the folder of Bothy now, because it imports bothy.",
			"Use --in with a folder in Bothy, such as --in examples."}
	}
	src := fmt.Sprintf(`// %s is a Bothy app. bothy wrote the first version from this sentence:
//
//	%s
//
// Add a part with a sentence, such as:
//
//	bothy create view notes with text as long text --in %s
package main

import (
	"bothy"
	"bothy/h"
	"bothy/ui"
)

func main() {
	app := bothy.New(%q)
	bothy.AddAccounts(app)
	app.Page("/", %q, bothy.SignedIn, func(c *bothy.Ctx) (h.Node, error) {
		return h.Group(ui.Head(%q), h.P("Write the content of this page.")), nil
	})
	app.Menu = []string{"/"}
	app.Run()
}
`, title(s.Name), s.Sentence, filepath.ToSlash(target), title(s.Name), title(s.Name), title(s.Name))
	f, err := goFile(filepath.Join(s.Name, "main.go"), src)
	if err != nil {
		return nil, err
	}
	p := &plan{App: dir, Files: []*fileWrite{f}, checkDir: target}
	p.Notes = append(p.Notes,
		"On the first start, the app makes the account admin and prints its password one time.",
		fmt.Sprintf("Start it with: go run ./%s", filepath.ToSlash(target)))
	return p, nil
}

// inBothy tells if dir is in the module bothy, so an app there can import it.
func inBothy(dir string) bool {
	d, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	for {
		if b, err := os.ReadFile(filepath.Join(d, "go.mod")); err == nil {
			for _, l := range strings.Split(string(b), "\n") {
				if f := strings.Fields(l); len(f) == 2 && f[0] == "module" {
					return f[1] == "bothy"
				}
			}
			return false
		}
		up := filepath.Dir(d)
		if up == d {
			return false
		}
		d = up
	}
}
