package main

import (
	"fmt"
	"go/ast"
	"go/format"
	gotypes "go/types"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// A view copies each field by name in its change action, and names each field
// in its form and its test. So add field and remove field change those lines
// too, or a new field would never save, and a removed one would not compile.

// viewOf finds the code that create view wrote for a table.
type viewCode struct {
	file     string       // trips.go
	change   *ast.FuncLit // func(v *Trip) error { v.Name = in.Data.Name ... }
	item     string       // views/trip.html
	test     string       // trips_test.go
	listCols *ast.CompositeLit
}

func (a *appCode) viewOf(table string) *viewCode {
	file := table + ".go"
	f, ok := a.files[file]
	if !ok {
		return nil
	}
	v := &viewCode{file: file, test: table + "_test.go"}
	dir := a.templatesDir
	if dir == "" {
		dir = "views"
	}
	ast.Inspect(f, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := c.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		switch {
		case sel.Sel.Name == "Change" && len(c.Args) == 3:
			if fl, ok := c.Args[2].(*ast.FuncLit); ok {
				v.change = fl
			}
		case sel.Sel.Name == "View" && len(c.Args) == 2:
			if l, ok := c.Args[0].(*ast.BasicLit); ok {
				if name, _ := strconv.Unquote(l.Value); name != table+".html" {
					v.item = filepath.Join(dir, name)
				}
			}
		}
		return true
	})
	ast.Inspect(f, func(n ast.Node) bool {
		if kv, ok := n.(*ast.KeyValueExpr); ok && isIdent(kv.Key, "Columns") {
			if cl, ok := kv.Value.(*ast.CompositeLit); ok {
				v.listCols = cl
			}
		}
		return true
	})
	if v.change == nil {
		return nil // Not a view: a table or code that a person wrote.
	}
	return v
}

// syncAdd adds a new field to the change action, the form and the test.
func (p *plan) syncAdd(table string, f *field, edits map[string][]edit) {
	a := p.app
	v := a.viewOf(table)
	if v == nil {
		return
	}
	body := v.change.Body.List
	last := body[len(body)-1]
	start, indent := a.lineStart(v.file, last.Pos())
	edits[v.file] = append(edits[v.file], edit{off: start, text: fmt.Sprintf("%sv.%s = in.Data.%s\n", indent, f.Go, f.Go)})

	value := ".Data." + f.Go
	if f.GoType != "string" {
		value = "(print " + value + ")"
	}
	fill := fmt.Sprintf("(fill %q %s)", f.Name, value)
	if !p.textEdit(v.item, regexp.MustCompile(`(?m)^(\s*)\(button "Save changes"\)`), "${1}"+fill+"\n${0}") {
		p.Notes = append(p.Notes, fmt.Sprintf("Add %s to the form in %s, so a person can change it.", fill, v.item))
	}
	entry := fmt.Sprintf("%q: %s", f.Name, testValue(f, false))
	changed := fmt.Sprintf("%q: %s", f.Name, testValue(f, true))
	p.textEdit(v.test, regexp.MustCompile(`(?m)^(\s*)r, _ := `+regexp.QuoteMeta(table)+`\.Get\(nil, id\)\n`),
		fmt.Sprintf("${0}${1}%sSaved(t, %q, r.Data.%s, change[%q])\n", table, f.Name, f.Go, f.Name))
	okAdd := p.textEdit(v.test, regexp.MustCompile(`(?m)^(\s*add := map\[string\]any\{.*)\}$`), "${1}, "+entry+"}")
	okChange := p.textEdit(v.test, regexp.MustCompile(`(?m)^(\s*change := map\[string\]any\{.*)\}$`), "${1}, "+changed+"}")
	if okAdd && okChange {
		p.checkTest = "Test" + camel(table)
	} else if _, err := os.Stat(filepath.Join(a.dir, v.test)); err == nil {
		p.Notes = append(p.Notes, fmt.Sprintf("Add %s to the test in %s.", f.Name, v.test))
	}
	p.Notes = append(p.Notes, fmt.Sprintf("bothy adds %s to change_%s and to its form. The list does not show it: add a column in %s if you want one.", f.Name, singular(table), v.file))
}

// syncRemove takes a field out of the lines that create view wrote. It gives
// the spans that go, so the check for other uses can skip them.
func (p *plan) syncRemove(table string, obj gotypes.Object, info *gotypes.Info, column string, edits map[string][]edit) []span {
	a := p.app
	v := a.viewOf(table)
	if v == nil {
		return nil
	}
	var spans []span
	cut := func(n ast.Node) {
		sp := a.lineSpan(v.file, n)
		for _, s := range spans {
			if s == sp {
				return
			}
		}
		spans = append(spans, sp)
		edits[v.file] = append(edits[v.file], edit{off: sp.start, del: sp.end - sp.start})
	}
	for _, st := range v.change.Body.List {
		if as, ok := st.(*ast.AssignStmt); ok && len(as.Lhs) == 1 {
			if sel, ok := as.Lhs[0].(*ast.SelectorExpr); ok && info.Uses[sel.Sel] == obj {
				cut(as)
			}
		}
	}
	if v.listCols != nil {
		for _, e := range v.listCols.Elts {
			uses := false
			ast.Inspect(e, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok && info.Uses[id] == obj {
					uses = true
				}
				return !uses
			})
			if uses {
				cut(e)
			}
		}
	}
	// The column in Search: []string{"name", "notes"}.
	ast.Inspect(a.files[v.file], func(n ast.Node) bool {
		if kv, ok := n.(*ast.KeyValueExpr); ok && isIdent(kv.Key, "Search") {
			if cl, ok := kv.Value.(*ast.CompositeLit); ok {
				if sp, ok := a.cutElt(v.file, cl, column); ok {
					spans = append(spans, sp)
					edits[v.file] = append(edits[v.file], edit{off: sp.start, del: sp.end - sp.start})
				}
			}
		}
		return true
	})
	q := regexp.QuoteMeta(strconv.Quote(column))
	p.textEdit(v.item, regexp.MustCompile(`(?m)^\s*\(fill `+q+` [^\n]*\)\n`), "")
	p.textEdit(v.test, regexp.MustCompile(`, `+q+`: ("(?:[^"\\]|\\.)*"|[^,}]+)`), "")
	p.textEdit(v.test, regexp.MustCompile(`(?m)^\s*`+regexp.QuoteMeta(table)+`Saved\(t, `+q+`, [^\n]*\n`), "")
	if _, err := os.Stat(filepath.Join(a.dir, v.test)); err == nil {
		p.checkTest = "Test" + camel(table)
	}
	return spans
}

// cutElt gives the span of the string value in a list, with its comma.
func (a *appCode) cutElt(file string, cl *ast.CompositeLit, value string) (span, bool) {
	for i, e := range cl.Elts {
		l, ok := e.(*ast.BasicLit)
		if v, _ := strconv.Unquote(l.Value); !ok || v != value {
			continue
		}
		start, end := a.offset(e.Pos()), a.offset(e.End())
		switch {
		case i+1 < len(cl.Elts):
			end = a.offset(cl.Elts[i+1].Pos())
		case i > 0:
			start = a.offset(cl.Elts[i-1].End())
		}
		return span{file, start, end}, true
	}
	return span{}, false
}

// textEdit changes a file that is not Go, such as a template or a test, and
// tells if the pattern was there. The file joins the plan as a change.
func (p *plan) textEdit(path string, re *regexp.Regexp, repl string) bool {
	if path == "" {
		return false
	}
	var fw *fileWrite
	for _, f := range p.Files {
		if f.Path == path {
			fw = f
		}
	}
	content := ""
	if fw != nil {
		content = fw.Content
	} else {
		b, err := os.ReadFile(filepath.Join(p.app.dir, path))
		if err != nil {
			return false
		}
		content = string(b)
		fw = &fileWrite{Path: path, Change: "change", before: b}
	}
	if !re.MatchString(content) {
		return false
	}
	content = re.ReplaceAllString(content, repl)
	if strings.HasSuffix(path, ".go") {
		if b, err := format.Source([]byte(content)); err == nil {
			content = string(b)
		}
	}
	if fw.Content == "" {
		p.Files = append(p.Files, fw)
	}
	fw.Content = content
	fw.Diff = diff(string(fw.before), fw.Content)
	return true
}
