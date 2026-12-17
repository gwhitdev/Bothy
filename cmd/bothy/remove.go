package main

import (
	"fmt"
	"go/ast"
	"go/importer"
	gotoken "go/token"
	gotypes "go/types"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Remove takes out what bothy wrote: the files of a view, a section, a page,
// an action or a job, their call in main and their place in the menu. bothy
// keeps no record of what it wrote, so it looks for its own file names and
// functions, and refuses everything else. The data in the database stays.

// typeInfo checks the types of the app, to find each use of a name.
func (a *appCode) typeInfo() (*gotypes.Info, error) {
	var files []*ast.File
	for _, f := range a.files {
		files = append(files, f)
	}
	info := &gotypes.Info{Defs: map[*ast.Ident]gotypes.Object{}, Uses: map[*ast.Ident]gotypes.Object{}}
	conf := gotypes.Config{Importer: importer.ForCompiler(a.fset, "source", nil)}
	if _, err := conf.Check("main", a.fset, files, info); err != nil {
		return nil, &planError{"The app does not compile, so bothy cannot find each use.", err.Error()}
	}
	return info, nil
}

// span is a part of a file that goes.
type span struct {
	file       string
	start, end int
}

func (a *appCode) fileOf(p gotoken.Pos) string { return filepath.Base(a.fset.Position(p).Filename) }

// lineSpan is the full lines of a node, with the line break after them.
func (a *appCode) lineSpan(file string, n ast.Node) span {
	start, _ := a.lineStart(file, n.Pos())
	end := a.offset(n.End())
	src := a.src[file]
	for end < len(src) && src[end] != '\n' {
		end++
	}
	if end < len(src) {
		end++
	}
	return span{file, start, end}
}

// usedElsewhere lists the lines that use a name from code that goes, in code
// that stays. Each would stop the build, so bothy refuses and shows them.
func (p *plan) usedElsewhere(gone map[string]bool, spans []span, what func(gotypes.Object) bool) ([]string, error) {
	a := p.app
	info, err := a.typeInfo()
	if err != nil {
		return nil, err
	}
	in := func(file string, off int) bool {
		for _, s := range spans {
			if s.file == file && off >= s.start && off < s.end {
				return true
			}
		}
		return false
	}
	seen := map[string]bool{}
	var out []string
	for id, o := range info.Uses {
		if o == nil || !o.Pos().IsValid() || !what(o) {
			continue
		}
		if f := a.fileOf(id.Pos()); !gone[f] && !in(f, a.offset(id.Pos())) {
			if l := fmt.Sprintf("%s:%d uses %s", f, a.line(id.Pos()), id.Name); !seen[l] {
				seen[l] = true
				out = append(out, l)
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

// goneFrom tells if an object is declared in a file that goes.
func (p *plan) goneFrom(gone map[string]bool) func(gotypes.Object) bool {
	return func(o gotypes.Object) bool {
		return o.Pkg() != nil && o.Pkg().Name() == "main" && gone[p.app.fileOf(o.Pos())] && o.Parent() == o.Pkg().Scope()
	}
}

// removeCode removes the file of fn, the other files, the call in main and
// the path in the menu.
func (p *plan) removeCode(what, file, fn, menu string, others []string, edits map[string][]edit) error {
	a := p.app
	f, ok := a.files[file]
	has := false
	if ok {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name.Name == fn {
				has = true
			}
		}
	}
	if !has {
		return &planError{fmt.Sprintf("bothy finds no function %s in %s, so it cannot remove %s.", fn, file, what),
			"bothy removes only the code that it wrote. Remove other code by hand."}
	}
	gone := map[string]bool{file: true}
	var spans []span

	// The call in main, such as addTrips(app).
	ast.Inspect(a.files[a.mainFile], func(n ast.Node) bool {
		if s, ok := n.(*ast.ExprStmt); ok {
			if c, ok := s.X.(*ast.CallExpr); ok {
				if id, ok := c.Fun.(*ast.Ident); ok && id.Name == fn {
					sp := a.lineSpan(a.mainFile, s)
					spans = append(spans, sp)
					edits[a.mainFile] = append(edits[a.mainFile], edit{off: sp.start, del: sp.end - sp.start})
				}
			}
		}
		return true
	})
	// The path in the menu.
	if a.menu != nil && menu != "" {
		if sp, ok := a.cutElt(a.menuFile, a.menu, menu); ok {
			spans = append(spans, sp)
			edits[a.menuFile] = append(edits[a.menuFile], edit{off: sp.start, del: sp.end - sp.start})
		}
	}
	uses, err := p.usedElsewhere(gone, spans, p.goneFrom(gone))
	if err != nil {
		return err
	}
	if len(uses) > 0 {
		return &planError{fmt.Sprintf("Code that stays uses %s:", what), strings.Join(uses, "\n") + "\nChange these lines first, then try again."}
	}
	for _, name := range append([]string{file}, others...) {
		path := filepath.Join(a.dir, name)
		b, err := os.ReadFile(path)
		if err != nil {
			continue // A test or a template that the person removed already.
		}
		p.Files = append(p.Files, &fileWrite{Path: name, Change: "remove", before: b})
	}
	return nil
}

func (p *plan) remove(s *sentence, edits map[string][]edit) error {
	a := p.app
	switch s.Noun {
	case "view", "section":
		t, ok := a.tables[s.Name]
		if !ok {
			return &planError{fmt.Sprintf("The app has no %s %s.", s.Noun, s.Name), ""}
		}
		if (s.Noun == "section") != (t.how == "Manage") {
			other := map[bool]string{true: "section", false: "view or a table"}[t.how == "Manage"]
			return &planError{fmt.Sprintf("%s is %s, not %s %s.", s.Name, article(other)+" "+other, article(s.Noun), s.Noun), "Use: bothy remove " + map[bool]string{true: "section", false: "view"}[t.how == "Manage"] + " " + s.Name}
		}
		// A link from a different table needs this table at the start.
		for name, d := range a.types {
			for _, f := range d.st.Fields.List {
				if r := strings.Fields(tagOf(f).Get("ref")); len(r) > 0 && r[0] == s.Name && name != t.typ && len(f.Names) > 0 {
					more := "Remove that link first."
					for table, u := range a.tables {
						if u.typ == name {
							more = "Remove the link first: bothy remove field " + snake(f.Names[0].Name) + " from " + table
						}
					}
					return &planError{fmt.Sprintf("%s.%s links to the table %s, and Bothy needs that table at the start.", name, f.Names[0].Name, s.Name), more}
				}
			}
		}
		var others []string
		if s.Noun == "view" {
			one := singular(s.Name)
			dir := a.templatesDir
			if dir == "" {
				dir = "views"
			}
			item := one + ".html"
			if one == s.Name {
				item = one + "_one.html"
			}
			// The singular can come from the clause singular: read it from the code.
			for _, f := range a.files {
				ast.Inspect(f, func(n ast.Node) bool {
					if c, ok := n.(*ast.CallExpr); ok && len(c.Args) == 2 {
						if sel, ok := c.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "View" {
							if l, ok := c.Args[0].(*ast.BasicLit); ok && a.fileOf(c.Pos()) == s.Name+".go" {
								if v, _ := strconv.Unquote(l.Value); v != s.Name+".html" {
									item = v
								}
							}
						}
					}
					return true
				})
			}
			others = []string{s.Name + "_test.go", filepath.Join(dir, s.Name+".html"), filepath.Join(dir, item)}
			if err := p.lastTemplates(dir, others, edits); err != nil {
				return err
			}
		}
		if err := p.removeCode(s.Noun+" "+s.Name, s.Name+".go", "add"+camel(s.Name), "/"+s.Name, others, edits); err != nil {
			return err
		}
		p.Notes = append(p.Notes, fmt.Sprintf("The table %s and its data stay in the database. Programs that call its actions now get 404.", s.Name))
	case "page":
		name := slug(s.Name)
		if err := p.removeCode("the page "+s.Name, "page_"+name+".go", "addPage"+camel(name), s.Name, nil, edits); err != nil {
			return err
		}
	case "action":
		if err := p.removeCode("the action "+s.Name, "action_"+s.Name+".go", "add"+camel(s.Name), "", nil, edits); err != nil {
			return err
		}
		p.Notes = append(p.Notes, fmt.Sprintf("Programs and agents that call %s now get 404.", s.Name))
	case "job":
		name := slug(s.Name)
		if err := p.removeCode(fmt.Sprintf("the job %q", s.Name), "job_"+name+".go", "addJob"+camel(name), "", nil, edits); err != nil {
			return err
		}
	case "field":
		return p.removeField(s, edits)
	}
	p.Notes = append(p.Notes, "Your own changes in these files go too. Use git to get them back.")
	return nil
}

// lastTemplates removes views.go and app.Templates when a view takes the last
// templates: Bothy stops an app whose folder of templates is empty.
func (p *plan) lastTemplates(dir string, going []string, edits map[string][]edit) error {
	a := p.app
	left := 0
	filepath.WalkDir(filepath.Join(a.dir, dir), func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".html") {
			rel, _ := filepath.Rel(a.dir, path)
			for _, g := range going {
				if g == rel {
					return nil
				}
			}
			left++
		}
		return nil
	})
	if left > 0 {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(a.dir, "views.go"))
	if err != nil || !strings.Contains(string(b), "holds the HTML templates") {
		p.Notes = append(p.Notes, fmt.Sprintf("The folder %s has no templates after this, and Bothy stops an app with an empty folder. Remove the call app.Templates too.", dir))
		return nil
	}
	// bothy made views.go and the call, so it removes them.
	ast.Inspect(a.files[a.mainFile], func(n ast.Node) bool {
		if s, ok := n.(*ast.ExprStmt); ok {
			if c, ok := s.X.(*ast.CallExpr); ok {
				if sel, ok := c.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Templates" {
					sp := a.lineSpan(a.mainFile, s)
					edits[a.mainFile] = append(edits[a.mainFile], edit{off: sp.start, del: sp.end - sp.start})
				}
			}
		}
		return true
	})
	p.Files = append(p.Files, &fileWrite{Path: "views.go", Change: "remove", before: b})
	return nil
}

func (p *plan) removeField(s *sentence, edits map[string][]edit) error {
	a := p.app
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
	tag := tagOf(x)
	if _, ok := tag.Lookup("owner"); ok {
		return &planError{fmt.Sprintf("%s is the owner of each row. Without it, each person sees each row.", s.Name),
			"bothy does not remove an owner. If you are sure, remove it by hand."}
	}
	if len(x.Names) != 1 {
		return &planError{fmt.Sprintf("The field %s shares its line with other fields.", camel(s.Name)), "Put it on a line of its own, then try again."}
	}
	// A different field that shows only when this one has a value.
	for c, f := range cols {
		if show := tagOf(f).Get("show"); strings.HasPrefix(show, s.Name+"=") {
			return &planError{fmt.Sprintf("The field %s shows only when %s has a value: show:%q.", c, s.Name, show), "Change that tag first."}
		}
	}
	sp := a.lineSpan(d.file, x)
	info, err := a.typeInfo()
	if err != nil {
		return err
	}
	obj := info.Defs[x.Names[0]]
	// The lines that create view wrote for the field go with it.
	synced := p.syncRemove(s.Table, obj, info, s.Name, edits)
	inSynced := func(file string, off int) bool {
		for _, s := range synced {
			if s.file == file && off >= s.start && off < s.end {
				return true
			}
		}
		return false
	}
	var uses []string
	seen := map[string]bool{}
	for id, o := range info.Uses {
		f := a.fileOf(id.Pos())
		if o != obj || inSynced(f, a.offset(id.Pos())) {
			continue
		}
		if l := fmt.Sprintf("%s:%d uses %s.%s", f, a.line(id.Pos()), typ, id.Name); !seen[l] {
			seen[l] = true
			uses = append(uses, l)
		}
	}
	if len(uses) > 0 {
		sort.Strings(uses)
		return &planError{fmt.Sprintf("Code uses the field %s.%s:", typ, x.Names[0].Name), strings.Join(uses, "\n") + "\nChange these lines first, then try again."}
	}
	edits[d.file] = append(edits[d.file], edit{off: sp.start, del: sp.end - sp.start})
	p.Notes = append(p.Notes,
		fmt.Sprintf("The column %s and its data stay in the database. To get the field back, add it with the same name.", s.Name),
		fmt.Sprintf("The JSON API and the MCP tools stop using %s. Tell the people who call the API.", s.Name))
	p.Notes = append(p.Notes, sqlUses(a, s.Name)...)
	p.Notes = append(p.Notes, templateUses(a.dir, x.Names[0].Name)...)
	return nil
}
