package main

import (
	"errors"
	"fmt"
	"go/ast"
	goparser "go/parser"
	gotoken "go/token"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

// appCode is what bothy knows about the Go code of an app. It reads the code
// with go/ast, so it finds declarations, not text that looks like them.
type appCode struct {
	dir    string
	fset   *gotoken.FileSet
	files  map[string]*ast.File // By file name in dir.
	src    map[string][]byte
	names  map[string]bool // Each name at the top of the package.
	types  map[string]structDecl
	tables map[string]tableDecl

	mainFile string
	appVar   string   // The name of the *bothy.App in main, such as app.
	run      ast.Stmt // app.Run()
	menu     *ast.CompositeLit
	menuFile string
	accounts bool // bothy.AddAccounts is in the code.
	users    bool // The code sets app.Users itself.

	templatesDir string // The folder in app.Templates(files, "views"), if the app has templates.

	pages      map[string]bool // Paths of pages, from Page, View, Manage and AddAccounts.
	jobs       map[string]bool // Names in app.Every.
	migrations map[string]bool // Names in app.Migrate.
	newStmt    ast.Stmt        // app := bothy.New(...)
}

type structDecl struct {
	file string
	st   *ast.StructType
}

type tableDecl struct {
	typ string // The struct, such as Trip.
	how string // OpenTable or Manage.
}

var errNoApp = errors.New("no app")

func loadApp(dir string) (*appCode, error) {
	names, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return nil, err
	}
	a := &appCode{dir: dir, fset: gotoken.NewFileSet(), files: map[string]*ast.File{}, src: map[string][]byte{},
		names: map[string]bool{}, types: map[string]structDecl{}, tables: map[string]tableDecl{},
		pages: map[string]bool{}, jobs: map[string]bool{}, migrations: map[string]bool{}}
	sort.Strings(names)
	for _, path := range names {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		f, err := goparser.ParseFile(a.fset, path, b, goparser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("The app does not compile: %v", err)
		}
		if f.Name.Name != "main" {
			return nil, errNoApp
		}
		name := filepath.Base(path)
		a.files[name], a.src[name] = f, b
		a.read(name, f)
	}
	if a.mainFile == "" {
		return nil, errNoApp
	}
	return a, nil
}

// bothyName is the name of the package bothy in a file. It is usually bothy.
func bothyName(f *ast.File) string {
	for _, imp := range f.Imports {
		if p, _ := strconv.Unquote(imp.Path.Value); p == "bothy" {
			if imp.Name != nil {
				return imp.Name.Name
			}
			return "bothy"
		}
	}
	return ""
}

// isBothy tells if e is pkg.name, such as bothy.New.
func isBothy(e ast.Expr, pkg string, names ...string) (string, bool) {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok || pkg == "" || id.Name != pkg {
		return "", false
	}
	for _, n := range names {
		if sel.Sel.Name == n {
			return n, true
		}
	}
	return "", false
}

func (a *appCode) read(name string, f *ast.File) {
	pkg := bothyName(f)
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				a.names[d.Name.Name] = true
			}
			if d.Recv == nil && d.Name.Name == "main" {
				a.readMain(name, d, pkg)
			}
		case *ast.GenDecl:
			for _, s := range d.Specs {
				switch s := s.(type) {
				case *ast.TypeSpec:
					a.names[s.Name.Name] = true
					if st, ok := s.Type.(*ast.StructType); ok {
						a.types[s.Name.Name] = structDecl{name, st}
					}
				case *ast.ValueSpec:
					for _, n := range s.Names {
						a.names[n.Name] = true
					}
				}
			}
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if as, ok := n.(*ast.AssignStmt); ok {
			for _, l := range as.Lhs {
				if sel, ok := l.(*ast.SelectorExpr); ok && sel.Sel.Name == "Users" {
					a.users = true
				}
			}
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if _, ok := isBothy(call.Fun, pkg, "AddAccounts"); ok {
			a.accounts, a.users = true, true
			a.pages["/sign-in"], a.pages["/account"], a.pages["/people"] = true, true, true
		}
		lit := func(i int) string {
			if i < len(call.Args) {
				if l, ok := call.Args[i].(*ast.BasicLit); ok && l.Kind == gotoken.STRING {
					s, _ := strconv.Unquote(l.Value)
					return s
				}
			}
			return ""
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
			switch sel.Sel.Name {
			case "Page", "View":
				if p := lit(0); strings.HasPrefix(p, "/") {
					a.pages[p] = true
				}
			case "Every":
				if n := lit(1); n != "" {
					a.jobs[n] = true
				}
			case "Migrate":
				if n := lit(0); n != "" {
					a.migrations[n] = true
				}
			}
		}
		ix, ok := call.Fun.(*ast.IndexExpr)
		if !ok {
			return true
		}
		how, ok := isBothy(ix.X, pkg, "OpenTable", "Manage")
		typ, ok2 := ix.Index.(*ast.Ident)
		if !ok || !ok2 {
			return true
		}
		if p := lit(1); how == "Manage" && p != "" {
			a.pages[p], a.pages[p+"/{id}"] = true, true
		}
		arg := 1
		if how == "Manage" {
			arg = 3
		}
		if len(call.Args) > arg {
			if lit, ok := call.Args[arg].(*ast.BasicLit); ok && lit.Kind == gotoken.STRING {
				if t, err := strconv.Unquote(lit.Value); err == nil {
					a.tables[t] = tableDecl{typ.Name, how}
				}
			}
		}
		return true
	})
}

func (a *appCode) readMain(name string, fn *ast.FuncDecl, pkg string) {
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.AssignStmt:
			if len(s.Lhs) == 1 && len(s.Rhs) == 1 {
				if call, ok := s.Rhs[0].(*ast.CallExpr); ok {
					if _, ok := isBothy(call.Fun, pkg, "New", "NewWith"); ok {
						if id, ok := s.Lhs[0].(*ast.Ident); ok {
							a.mainFile, a.appVar, a.newStmt = name, id.Name, s
						}
					}
				}
				if sel, ok := s.Lhs[0].(*ast.SelectorExpr); ok && sel.Sel.Name == "Menu" {
					if lit, ok := s.Rhs[0].(*ast.CompositeLit); ok {
						a.menu, a.menuFile = lit, name
					}
				}
			}
		case *ast.ExprStmt:
			if call, ok := s.X.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Templates" && len(call.Args) == 2 {
					if lit, ok := call.Args[1].(*ast.BasicLit); ok && lit.Kind == gotoken.STRING {
						a.templatesDir, _ = strconv.Unquote(lit.Value)
					}
				}
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Run" && len(call.Args) == 0 {
					if id, ok := sel.X.(*ast.Ident); ok && id.Name == a.appVar {
						a.run = s
					}
				}
			}
		}
		return true
	})
}

// columns gives the column of each field of a struct, as Bothy finds it.
func columns(st *ast.StructType) map[string]*ast.Field {
	out := map[string]*ast.Field{}
	for _, f := range st.Fields.List {
		for _, n := range f.Names {
			col := snake(n.Name)
			if c := tagOf(f).Get("name"); c != "" {
				col = c
			}
			out[col] = f
		}
	}
	return out
}

func tagOf(f *ast.Field) reflect.StructTag {
	if f.Tag == nil {
		return ""
	}
	s, _ := strconv.Unquote(f.Tag.Value)
	return reflect.StructTag(s)
}

func (a *appCode) offset(p gotoken.Pos) int { return a.fset.Position(p).Offset }

// lineStart gives the offset where the line of p starts, and its indent.
func (a *appCode) lineStart(file string, p gotoken.Pos) (int, string) {
	src := a.src[file]
	off := a.offset(p)
	start := off
	for start > 0 && src[start-1] != '\n' {
		start--
	}
	return start, string(src[start:off])
}

func (a *appCode) line(p gotoken.Pos) int { return a.fset.Position(p).Line }
