package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/importer"
	gotoken "go/token"
	gotypes "go/types"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// plan is the change that a sentence makes. Nothing is written until the
// person says yes or gives --yes.
type plan struct {
	App     string       `json:"app"`
	Files   []*fileWrite `json:"files"`
	Notes   []string     `json:"notes,omitempty"`
	Written bool         `json:"written"`
	Checks  []checkRun   `json:"checks,omitempty"`

	app       *appCode
	checkTest string // A test that bothy wrote, to run after the other checks.
	checkDir  string // The folder for the checks, if it is not App.
}

type fileWrite struct {
	Path    string `json:"path"`
	Change  string `json:"change"` // new or change
	Content string `json:"content"`
	Diff    string `json:"diff,omitempty"`

	before []byte // nil for a new file
}

type checkRun struct {
	Command string `json:"command"`
	OK      bool   `json:"ok"`
	Output  string `json:"output,omitempty"`
}

// errNoUsers explains a rule of Bothy: AskHuman needs App.Users.
var errNoUsers = &planError{"The app has no accounts, and a person must sign in to approve a remove.",
	"Bothy stops such an app at the start. Add bothy.AddAccounts(app) to main, or set app.Users, then try again."}

// planError is a reason not to make a plan, with code 2.
type planError struct{ msg, more string }

func (e *planError) Error() string { return e.msg }

type edit struct {
	off, del int
	text     string
}

// writes tells if bothy can write the code of a sentence in this version.
func writes(s *sentence) bool {
	switch s.Verb + " " + s.Noun {
	case "create table", "create section", "add field", "rename field", "create view",
		"create page", "create action", "create job", "create migration", "create accounts", "create app":
		return true
	}
	return s.Verb == "remove"
}

func makePlan(s *sentence, dir string) (*plan, error) {
	if s.Verb == "create" && s.Noun == "app" {
		return newApp(s, dir)
	}
	a, err := loadApp(dir)
	if err == errNoApp {
		return nil, &planError{fmt.Sprintf("The folder %s has no Bothy app.", dir),
			"Run bothy in the folder of the app, or add --in and the folder, such as --in examples/trips. The app is a package main that calls bothy.New."}
	}
	if err != nil {
		return nil, &planError{msg: err.Error()}
	}
	p := &plan{App: dir, app: a}
	edits := map[string][]edit{}
	switch s.Verb + " " + s.Noun {
	case "create table", "create section":
		err = p.newTable(s, edits)
	case "create view":
		err = p.newView(s, edits)
	case "create page":
		err = p.newPage(s, edits)
	case "create action":
		err = p.newAction(s, edits)
	case "create job":
		err = p.newJob(s, edits)
	case "create migration":
		err = p.newMigration(s, edits)
	case "create accounts":
		err = p.newAccounts(edits)
	default:
		if s.Verb == "remove" {
			err = p.remove(s, edits)
		}
	case "add field":
		err = p.addField(s, edits)
	case "rename field":
		err = p.renameField(s, edits)
	}
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(edits))
	for n := range edits {
		names = append(names, n)
	}
	sort.Strings(names)
	defer p.dropDoneNotes()
	for _, n := range names {
		after := apply(a.src[n], edits[n])
		out, err := format.Source(after)
		if err != nil {
			return nil, fmt.Errorf("bothy made Go that does not compile in %s: %v", n, err)
		}
		p.Files = append(p.Files, &fileWrite{Path: n, Change: "change", Content: string(out), Diff: diff(string(a.src[n]), string(out)), before: a.src[n]})
	}
	return p, nil
}

var checkNote = regexp.MustCompile(`^Check ([^:]+):(\d+)\.`)

// dropDoneNotes drops a note that asks to check a line that this plan
// removes or changes itself.
func (p *plan) dropDoneNotes() {
	gone := map[string]bool{}
	for _, f := range p.Files {
		for _, l := range strings.Split(f.Diff, "\n") {
			if fs := strings.Fields(l); len(fs) >= 2 && fs[0] == "-" {
				gone[f.Path+":"+fs[1]] = true
			}
		}
	}
	var keep []string
	for _, n := range p.Notes {
		if m := checkNote.FindStringSubmatch(n); m != nil && gone[m[1]+":"+m[2]] {
			continue
		}
		keep = append(keep, n)
	}
	p.Notes = keep
}

func apply(src []byte, edits []edit) []byte {
	sort.Slice(edits, func(i, j int) bool { return edits[i].off > edits[j].off })
	out := append([]byte(nil), src...)
	for _, e := range edits {
		out = append(out[:e.off], append([]byte(e.text), out[e.off+e.del:]...)...)
	}
	return out
}

// tableOf finds the struct of a table.
func (p *plan) tableOf(table string) (structDecl, string, error) {
	t, ok := p.app.tables[table]
	if !ok {
		var all []string
		for n := range p.app.tables {
			all = append(all, n)
		}
		sort.Strings(all)
		more := "The app has no tables."
		if len(all) > 0 {
			more = "The tables are " + list(all, "and") + "."
		}
		return structDecl{}, "", &planError{fmt.Sprintf("The app has no table %q.", table) + meanQ(table, all), more}
	}
	d, ok := p.app.types[t.typ]
	if !ok {
		return structDecl{}, "", &planError{fmt.Sprintf("bothy cannot find the struct %s of the table %s in this folder.", t.typ, table), ""}
	}
	return d, t.typ, nil
}

// refsOK checks that each link goes to a table that the app has.
func (p *plan) refsOK(fields []*field, self string) error {
	for _, f := range fields {
		ref := f.ref
		if f.kind == "owner" {
			ref = "accounts"
		}
		if ref == "" || ref == self {
			continue
		}
		if ref == "accounts" && !p.app.accounts {
			return &planError{"Rows that each person owns need accounts, and the app has none.", "Add bothy.AddAccounts(app) to main, then try again."}
		}
		if _, ok := p.app.tables[ref]; !ok && ref != "accounts" {
			return &planError{fmt.Sprintf("The field %s links to the table %s, and the app has no table %s.", f.Name, ref, ref), "Make that table first."}
		}
	}
	return nil
}

func (p *plan) newTable(s *sentence, edits map[string][]edit) error {
	a := p.app
	file := s.Name + ".go"
	fn := "add" + camel(s.Name)
	switch {
	case a.tables[s.Name].typ != "":
		return &planError{fmt.Sprintf("The app already has the table %s.", s.Name), "To add a field, use: bothy add field notes to " + s.Name}
	case a.names[s.Type]:
		return &planError{fmt.Sprintf("The app already has the name %s.", s.Type), "Use the clause singular to give the type a different name."}
	case a.names[fn]:
		return &planError{fmt.Sprintf("The app already has the function %s.", fn), ""}
	}
	if _, err := os.Stat(filepath.Join(a.dir, file)); err == nil {
		return &planError{fmt.Sprintf("The file %s is already in the app.", file), ""}
	}
	if err := p.refsOK(s.Fields, s.Name); err != nil {
		return err
	}
	if s.Noun == "section" && a.pages["/"+s.Name] {
		return &planError{fmt.Sprintf("The app already has the page /%s.", s.Name), ""}
	}
	if s.Noun == "section" && !a.users {
		return errNoUsers
	}

	var b strings.Builder
	b.WriteString("package main\n\nimport \"bothy\"\n\n")
	fmt.Fprintf(&b, "// %s is one row of the table %s.\n", s.Type, s.Name)
	b.WriteString(structCode(s))
	fmt.Fprintf(&b, "\n// %s declares the table %s. bothy wrote the first version from this sentence:\n//\n//\t%s\n", fn, s.Name, s.Sentence)
	if s.Noun == "section" {
		fmt.Fprintf(&b, "func %s(app *bothy.App) *bothy.Table[%s] {\n\treturn bothy.Manage[%s](app, %q, %q, %q, %s)\n}\n",
			fn, s.Type, s.Type, "/"+s.Name, s.Title, s.Name, s.Policy)
	} else {
		fmt.Fprintf(&b, "func %s(app *bothy.App) *bothy.Table[%s] {\n\treturn bothy.OpenTable[%s](app, %q)\n}\n", fn, s.Type, s.Type, s.Name)
	}
	src, err := format.Source([]byte(b.String()))
	if err != nil {
		return fmt.Errorf("bothy made Go that does not compile: %v", err)
	}
	p.Files = append(p.Files, &fileWrite{Path: file, Change: "new", Content: string(src)})

	call := fmt.Sprintf("%s(%s)", fn, a.appVar)
	if a.run == nil {
		p.Notes = append(p.Notes, fmt.Sprintf("bothy cannot find %s.Run() in main. Add this line to main, before Run: %s", a.appVar, call))
		return nil
	}
	start, indent := a.lineStart(a.mainFile, a.run.Pos())
	edits[a.mainFile] = append(edits[a.mainFile], edit{off: start, text: indent + call + "\n"})
	if s.Noun != "section" {
		return nil
	}
	path := strconv.Quote("/" + s.Name)
	switch {
	case a.menu != nil && len(a.menu.Elts) > 0:
		edits[a.menuFile] = append(edits[a.menuFile], edit{off: a.offset(a.menu.Rbrace), text: ", " + path})
	case a.menu != nil:
		edits[a.menuFile] = append(edits[a.menuFile], edit{off: a.offset(a.menu.Rbrace), text: path})
	default:
		edits[a.mainFile] = append(edits[a.mainFile], edit{off: start, text: fmt.Sprintf("%s%s.Menu = []string{%s}\n", indent, a.appVar, path)})
	}
	return nil
}

func (p *plan) addField(s *sentence, edits map[string][]edit) error {
	d, typ, err := p.tableOf(s.Table)
	if err != nil {
		return err
	}
	f := s.Fields[0]
	cols := columns(d.st)
	if _, ok := cols[f.Name]; ok {
		return &planError{fmt.Sprintf("The struct %s already has the column %s.", typ, f.Name), ""}
	}
	for _, x := range d.st.Fields.List {
		for _, n := range x.Names {
			if n.Name == f.Go {
				return &planError{fmt.Sprintf("The struct %s already has the field %s.", typ, f.Go), ""}
			}
		}
	}
	if err := p.refsOK([]*field{f}, s.Table); err != nil {
		return err
	}
	start, _ := p.app.lineStart(d.file, d.st.Fields.Closing)
	text := "\t" + fieldLine(f) + "\n"
	if p.app.line(d.st.Fields.Opening) == p.app.line(d.st.Fields.Closing) {
		start, text = p.app.offset(d.st.Fields.Closing), "\n\t"+fieldLine(f)+"\n"
	}
	edits[d.file] = append(edits[d.file], edit{off: start, text: text})
	p.syncAdd(s.Table, f, edits)
	p.Notes = append(p.Notes, fmt.Sprintf("Old rows get an empty %s. The JSON API and the MCP tools get the field %s.", f.Name, f.Name))
	if !f.optional && f.kind != "bool" {
		p.Notes = append(p.Notes, fmt.Sprintf("The field is necessary, so each form and program must now send %s. Add optional to the sentence if that is not correct.", f.Name))
	}
	return nil
}

func (p *plan) renameField(s *sentence, edits map[string][]edit) error {
	d, typ, err := p.tableOf(s.Table)
	if err != nil {
		return err
	}
	cols := columns(d.st)
	x, ok := cols[s.Name]
	if !ok {
		var all []string
		for c := range cols {
			all = append(all, c)
		}
		sort.Strings(all)
		return &planError{fmt.Sprintf("The table %s has no column %s.", s.Table, s.Name) + meanQ(s.Name, all), "The columns are " + list(all, "and") + "."}
	}
	if _, ok := cols[s.NewName]; ok {
		return &planError{fmt.Sprintf("The table %s already has the column %s.", s.Table, s.NewName), ""}
	}
	tag := tagOf(x)
	switch {
	case len(x.Names) != 1:
		return &planError{fmt.Sprintf("The field %s shares its line with other fields.", camel(s.Name)), "Put it on a line of its own, then try again."}
	case tag.Get("name") != "":
		return &planError{fmt.Sprintf("The column %s comes from the tag name, not from the field.", s.Name), "Change the tag name, and add was:\"" + s.Name + "\"."}
	case tag.Get("was") != "":
		return &planError{fmt.Sprintf("The field already has was:%q from an earlier rename.", tag.Get("was")),
			"Remove it when each copy of the app has started one time with it. Then rename again."}
	}
	oldGo, newGo := x.Names[0].Name, camel(s.NewName)
	for _, f := range d.st.Fields.List {
		for _, n := range f.Names {
			if n.Name == newGo {
				return &planError{fmt.Sprintf("The struct %s already has the field %s.", typ, newGo), ""}
			}
		}
	}

	// Find each use of the field with the types of Go, not with text.
	a := p.app
	var files []*ast.File
	byFile := map[*ast.File]string{}
	for n, f := range a.files {
		files = append(files, f)
		byFile[f] = n
	}
	info := &gotypes.Info{Defs: map[*ast.Ident]gotypes.Object{}, Uses: map[*ast.Ident]gotypes.Object{}}
	conf := gotypes.Config{Importer: importer.ForCompiler(a.fset, "source", nil)}
	if _, err := conf.Check("main", a.fset, files, info); err != nil {
		return &planError{"The app does not compile, so bothy cannot find each use of the field.", err.Error()}
	}
	obj := info.Defs[x.Names[0]]
	n := 0
	for _, m := range []map[*ast.Ident]gotypes.Object{info.Defs, info.Uses} {
		for id, o := range m {
			if o != obj {
				continue
			}
			file := filepath.Base(a.fset.Position(id.Pos()).Filename)
			edits[file] = append(edits[file], edit{off: a.offset(id.Pos()), del: len(oldGo), text: newGo})
			n++
		}
	}
	// The tag: add was, so Bothy renames the column and keeps the data.
	was := `was:` + strconv.Quote(s.Name)
	if x.Tag == nil {
		edits[d.file] = append(edits[d.file], edit{off: a.offset(x.Type.End()), text: " `" + was + "`"})
	} else {
		now := strings.TrimSpace(string(tag) + " " + was)
		lit := "`" + now + "`"
		if strings.ContainsRune(now, '`') {
			lit = strconv.Quote(now)
		}
		edits[d.file] = append(edits[d.file], edit{off: a.offset(x.Tag.Pos()), del: len(x.Tag.Value), text: lit})
	}
	uses := fmt.Sprintf("%d uses", n-1)
	if n-1 == 1 {
		uses = "1 use"
	}
	p.Notes = append(p.Notes,
		fmt.Sprintf("bothy changes %s of %s.%s in Go.", uses, typ, oldGo),
		fmt.Sprintf("Keep was:%q until each copy of the app has started one time with it.", s.Name),
		fmt.Sprintf("The JSON API and the MCP tools now use %s, not %s. Tell the people who call the API.", s.NewName, s.Name))
	p.Notes = append(p.Notes, sqlUses(a, s.Name)...)
	p.Notes = append(p.Notes, templateUses(a.dir, oldGo)...)
	return nil
}

// sqlUses finds text in Go strings that names the column, such as SQL or
// Sort: "name". The types of Go cannot see into a string, so bothy shows the
// lines and changes nothing.
func sqlUses(a *appCode, column string) []string {
	re := regexp.MustCompile(`\b` + regexp.QuoteMeta(column) + `\b`)
	var out []string
	var names []string
	for n := range a.files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		ast.Inspect(a.files[n], func(x ast.Node) bool {
			if f, ok := x.(*ast.Field); ok {
				return f.Tag == nil // A struct tag is not SQL.
			}
			lit, ok := x.(*ast.BasicLit)
			if !ok || lit.Kind != gotoken.STRING {
				return true
			}
			if s, err := strconv.Unquote(lit.Value); err == nil && re.MatchString(s) {
				out = append(out, fmt.Sprintf("Check %s:%d. A string has the word %s. If it is SQL or a column, change it before you deploy: bothy does not change strings, and the checks cannot find this. %s",
					n, a.line(lit.Pos()), column, short(lit.Value)))
			}
			return true
		})
	}
	return out
}

func short(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 70 {
		return s[:67] + "..."
	}
	return s
}

// templateUses finds .Name in templates. bothy cannot know their types, so
// it shows the lines and changes nothing.
func templateUses(dir, goName string) []string {
	re := regexp.MustCompile(`\.` + regexp.QuoteMeta(goName) + `\b`)
	var out []string
	filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".html") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		for i, l := range strings.Split(string(b), "\n") {
			if re.MatchString(l) {
				rel, _ := filepath.Rel(dir, path)
				out = append(out, fmt.Sprintf("Check %s:%d. A template uses .%s, and bothy does not change templates: %s", rel, i+1, goName, strings.TrimSpace(l)))
			}
		}
		return nil
	})
	return out
}

// text shows the plan to a person.
func (p *plan) text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Plan for %s.\n", p.App)
	for _, f := range p.Files {
		if f.Change == "new" {
			fmt.Fprintf(&b, "\nNew file %s\n", f.Path)
			for _, l := range strings.Split(strings.TrimSuffix(f.Content, "\n"), "\n") {
				b.WriteString(strings.TrimRight("  "+l, " \t") + "\n")
			}
		} else if f.Change == "remove" {
			fmt.Fprintf(&b, "\nRemove file %s (%d lines)\n", f.Path, strings.Count(string(f.before), "\n"))
		} else {
			fmt.Fprintf(&b, "\nChange %s\n%s", f.Path, f.Diff)
		}
	}
	if len(p.Notes) > 0 {
		b.WriteString("\nNotes\n")
		for _, n := range p.Notes {
			fmt.Fprintf(&b, "  %s\n", n)
		}
	}
	return b.String()
}

// write writes the files, runs the checks, and puts each file back if a
// check fails. It returns 9 if a file changed after bothy read it.
func (p *plan) write() int {
	for _, f := range p.Files {
		now, err := os.ReadFile(filepath.Join(p.App, f.Path))
		if f.Change == "new" && err == nil || f.Change != "new" && !bytes.Equal(now, f.before) {
			return 9
		}
	}
	var made []string // Folders that bothy made, to remove on undo.
	undo := func() {
		for _, f := range p.Files {
			path := filepath.Join(p.App, f.Path)
			if f.Change == "new" {
				os.Remove(path)
			} else {
				os.MkdirAll(filepath.Dir(path), 0o755) // A remove can take a folder.
				os.WriteFile(path, f.before, 0o644)
			}
		}
		for i := len(made) - 1; i >= 0; i-- {
			os.Remove(made[i]) // Only an empty folder goes.
		}
	}
	for _, f := range p.Files {
		path := filepath.Join(p.App, f.Path)
		if d := filepath.Dir(path); d != p.App {
			if _, err := os.Stat(d); err != nil {
				made = append(made, d)
				os.MkdirAll(d, 0o755)
			}
		}
		if f.Change == "remove" {
			if err := os.Remove(path); err != nil {
				undo()
				p.Checks = append(p.Checks, checkRun{Command: "remove " + f.Path, Output: err.Error()})
				return 1
			}
			if d := filepath.Dir(path); d != p.App {
				os.Remove(d) // Only an empty folder goes.
			}
			continue
		}
		if err := os.WriteFile(path, []byte(f.Content), 0o644); err != nil {
			undo()
			p.Checks = append(p.Checks, checkRun{Command: "write " + f.Path, Output: err.Error()})
			return 1
		}
	}
	p.Written = true
	checks := [][]string{{"go", "vet", "."}, {"go", "run", ".", "describe"}}
	if p.checkTest != "" {
		checks = append(checks, []string{"go", "test", "-run", "^" + p.checkTest + "$", "."})
	}
	for _, c := range checks {
		cmd := exec.Command(c[0], c[1:]...)
		cmd.Dir = p.App
		if p.checkDir != "" {
			cmd.Dir = p.checkDir
		}
		out, err := cmd.CombinedOutput()
		r := checkRun{Command: strings.Join(c, " "), OK: err == nil}
		if err != nil {
			r.Output = strings.TrimSpace(string(out))
		}
		p.Checks = append(p.Checks, r)
		if err != nil {
			undo()
			p.Written = false
			return 1
		}
	}
	return 0
}

func (p *plan) checksText() string {
	var b strings.Builder
	b.WriteString("Checks\n")
	for _, c := range p.Checks {
		state := "correct"
		if !c.OK {
			state = "failed"
		}
		fmt.Fprintf(&b, "  %-22s %s\n", c.Command, state)
		if c.Output != "" {
			// The message is at the start. The trace of the goroutines is noise here.
			msg, _, _ := strings.Cut(c.Output, "\n\ngoroutine ")
			lines := strings.Split(msg, "\n")
			for _, l := range lines[:min(len(lines), 10)] {
				b.WriteString("    " + l + "\n")
			}
		}
	}
	return b.String()
}

// diff shows the lines that change, with their numbers in the new file.
func diff(a, b string) string {
	x, y := strings.Split(a, "\n"), strings.Split(b, "\n")
	// lcs[i][j] is the length of the longest common part of x[i:] and y[j:].
	lcs := make([][]int, len(x)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(y)+1)
	}
	for i := len(x) - 1; i >= 0; i-- {
		for j := len(y) - 1; j >= 0; j-- {
			if x[i] == y[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	var out strings.Builder
	// A removed line has its number in the old file, an added line in the new.
	line := func(sign string, n int, s string) {
		fmt.Fprintf(&out, "  %s %4d  %s\n", sign, n, strings.TrimRight(strings.ReplaceAll(s, "\t", "    "), " "))
	}
	i, j := 0, 0
	for i < len(x) || j < len(y) {
		switch {
		case i < len(x) && j < len(y) && x[i] == y[j]:
			i, j = i+1, j+1
		case i < len(x) && (j == len(y) || lcs[i+1][j] >= lcs[i][j+1]):
			line("-", i+1, x[i])
			i++
		default:
			line("+", j+1, y[j])
			j++
		}
	}
	return out.String()
}
