package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	gotoken "go/token"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// show app and check read an app. They change nothing.

type described struct {
	App   string `json:"app"`
	Pages []struct {
		Path, Title, Who string
	} `json:"pages"`
	Actions []struct {
		Name     string `json:"name"`
		About    string `json:"about"`
		Who      string `json:"who"`
		Callers  string `json:"callers"`
		AskHuman bool   `json:"ask_human"`
		ReadOnly bool   `json:"read_only"`
	} `json:"actions"`
}

func describeApp(dir string) ([]byte, error) {
	cmd := exec.Command("go", "run", ".", "describe")
	cmd.Dir = dir
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg, _, _ := strings.Cut(stderr.String(), "\n\ngoroutine ")
		return nil, &planError{"The app does not start.", strings.TrimSpace(msg)}
	}
	return out, nil
}

func noApp(dir string, err error) error {
	if err == errNoApp {
		return &planError{fmt.Sprintf("The folder %s has no Bothy app.", dir),
			"Run bothy in the folder of the app, or add --in and the folder, such as --in examples/trips. The app is a package main that calls bothy.New."}
	}
	return &planError{msg: err.Error()}
}

// showApp writes the pages and the actions of an app, with their policies.
func showApp(dir string, asJSON bool, out io.Writer) error {
	if _, err := loadApp(dir); err != nil {
		return noApp(dir, err)
	}
	raw, err := describeApp(dir)
	if err != nil {
		return err
	}
	if asJSON {
		fmt.Fprintf(out, "{\"result\": %s}\n", strings.TrimSpace(string(raw)))
		return nil
	}
	var d described
	if err := json.Unmarshal(raw, &d); err != nil {
		return err
	}
	who := func(w string) string {
		if r, ok := strings.CutPrefix(w, "role:"); ok {
			return "role " + r
		}
		return w
	}
	fmt.Fprintf(out, "%s\n\nPages\n", d.App)
	for _, p := range d.Pages {
		fmt.Fprintf(out, "  %-24s %-14s %s\n", p.Path, who(p.Who), p.Title)
	}
	fmt.Fprintf(out, "\nActions\n")
	for _, a := range d.Actions {
		var notes []string
		switch a.Callers {
		case "humans":
			notes = append(notes, "people only")
		case "form":
			notes = append(notes, "form only")
		case "machines":
			notes = append(notes, "programs only")
		}
		if a.AskHuman {
			notes = append(notes, "asks a person")
		}
		if a.ReadOnly {
			notes = append(notes, "reads only")
		}
		fmt.Fprintf(out, "  %-24s %-14s %s\n", a.Name, who(a.Who), strings.Join(notes, ", "))
	}
	fmt.Fprintf(out, "\nA program can use each action that is not for people or a form only, with the same policy.\n")
	return nil
}

type finding struct {
	Where string `json:"where"`
	Rule  string `json:"rule"`
}

type checkResult struct {
	Checks  []checkRun `json:"checks"`
	Reviews []finding  `json:"review"`
}

// checkApp runs go vet, describe and go test, and looks for the rules in
// AGENTS.md that the compiler and Bothy cannot see.
func checkApp(dir string) (*checkResult, int, error) {
	a, err := loadApp(dir)
	if err != nil {
		return nil, 2, noApp(dir, err)
	}
	r := &checkResult{}
	code := 0
	for _, c := range [][]string{{"go", "vet", "."}, {"go", "run", ".", "describe"}, {"go", "test", "."}} {
		cmd := exec.Command(c[0], c[1:]...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		run := checkRun{Command: strings.Join(c, " "), OK: err == nil}
		if err != nil {
			run.Output = strings.TrimSpace(string(out))
			code = 1
		}
		r.Checks = append(r.Checks, run)
	}
	r.Reviews = a.rules()
	if code == 0 && len(r.Reviews) > 0 {
		code = 8
	}
	return r, code, nil
}

func (r *checkResult) text() string {
	p := &plan{Checks: r.Checks}
	var b strings.Builder
	b.WriteString(p.checksText())
	if len(r.Reviews) == 0 {
		b.WriteString("\nThe code follows the rules that bothy can check.\n")
		return b.String()
	}
	b.WriteString("\nReview\n")
	for _, f := range r.Reviews {
		fmt.Fprintf(&b, "  %s\n    %s\n", f.Where, f.Rule)
	}
	b.WriteString("\nbothy cannot be sure of each line here. Change the code, or keep it if it is correct.\n")
	return b.String()
}

// rules finds code that breaks a rule of AGENTS.md.
func (a *appCode) rules() []finding {
	var out []finding
	add := func(p gotoken.Pos, rule string) {
		out = append(out, finding{fmt.Sprintf("%s:%d", a.fileOf(p), a.line(p)), rule})
	}
	owned := map[string]bool{}
	for table, t := range a.tables {
		if d, ok := a.types[t.typ]; ok {
			for _, f := range d.st.Fields.List {
				if _, ok := tagOf(f).Lookup("owner"); ok {
					owned[table] = true
				}
			}
		}
	}
	var names []string
	for n := range a.files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		f := a.files[n]
		pkg := bothyName(f)
		var stack []ast.Node
		ast.Inspect(f, func(node ast.Node) bool {
			if node == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			stack = append(stack, node)
			switch x := node.(type) {
			case *ast.BasicLit:
				if x.Kind == gotoken.STRING && !isTag(stack) {
					s, _ := strconv.Unquote(x.Value)
					for table := range owned {
						if sqlOn(s, table) && !strings.Contains(s, ":me") && !inside(stack, "AllOwners") {
							add(x.Pos(), fmt.Sprintf("SQL on the table %s, which has an owner, without :me. Bothy refuses it when it runs. Limit the rows with :me, such as: where person = :me.", table))
						}
					}
				}
			case *ast.CallExpr:
				if name, ok := isBothy(x.Fun, pkg, "Action"); ok && name == "Action" {
					a.actionRules(x, pkg, add)
				}
				if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
					switch {
					case sel.Sel.Name == "Unsafe" && isIdent(sel.X, "h"):
						add(x.Pos(), "h.Unsafe shows HTML as it is. Check that no text from a user is in it.")
					case sel.Sel.Name == "AllOwners":
						add(x.Pos(), "AllOwners shows the rows of each person. Use it only on a page for admins.")
					case sel.Sel.Name == "Page" && len(x.Args) == 4:
						if fl, ok := x.Args[3].(*ast.FuncLit); ok {
							changes(fl, func(p gotoken.Pos, what string) {
								add(p, what+" in a page. A page cannot change data, and SQLite refuses it. Use an action.")
							})
						}
					case sel.Sel.Name == "Each" && isIdent(sel.X, "h") && len(x.Args) == 2:
						if fl, ok := x.Args[1].(*ast.FuncLit); ok && !calls(fl, "Key") {
							add(x.Pos(), "Each repeated element needs h.Key(row.ID), so a live page can update it.")
						}
					}
				}
			}
			return true
		})
	}
	out = append(out, templateRules(a)...)
	sort.SliceStable(out, func(i, j int) bool {
		fi, li, _ := strings.Cut(out[i].Where, ":")
		fj, lj, _ := strings.Cut(out[j].Where, ":")
		ni, _ := strconv.Atoi(li)
		nj, _ := strconv.Atoi(lj)
		return fi < fj || fi == fj && ni < nj
	})
	return out
}

func (a *appCode) actionRules(x *ast.CallExpr, pkg string, add func(gotoken.Pos, string)) {
	if len(x.Args) < 5 {
		return
	}
	l, ok := x.Args[1].(*ast.BasicLit)
	if !ok {
		return
	}
	name, _ := strconv.Unquote(l.Value)
	opts := map[string]bool{}
	for _, o := range x.Args[5:] {
		if c, ok := o.(*ast.CallExpr); ok {
			if n, ok := isBothy(c.Fun, pkg, "AskHuman", "HumansOnly", "FormOnly", "ReadOnly", "Limit", "MachinesOnly"); ok {
				opts[n] = true
			}
		}
	}
	program := !opts["HumansOnly"] && !opts["FormOnly"]
	for _, w := range askWords {
		if (name == w || strings.HasPrefix(name, w+"_")) && program && !opts["AskHuman"] {
			add(x.Pos(), fmt.Sprintf("%s can %s, and a program can call it without a person. Add bothy.AskHuman with a sentence that names the item.", name, w))
		}
	}
	if strings.Contains(name, "sign_in") || strings.Contains(name, "log_in") || strings.Contains(name, "login") {
		if !opts["Limit"] || !opts["HumansOnly"] {
			add(x.Pos(), fmt.Sprintf("%s signs in. Give it bothy.HumansOnly() and bothy.Limit, so a program cannot guess passwords.", name))
		}
	}
	if fl, ok := x.Args[4].(*ast.FuncLit); ok && !opts["ReadOnly"] {
		ast.Inspect(fl.Body, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok {
				if sel, ok := c.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "After" {
					return false // Work in c.After runs after the commit.
				}
				if sel, ok := c.Fun.(*ast.SelectorExpr); ok && isIdent(sel.X, "http") {
					add(c.Pos(), fmt.Sprintf("%s calls a different server and can change data. The writer waits for the answer. Use c.After or app.Every.", name))
				}
			}
			return true
		})
	}
}

func isIdent(e ast.Expr, name string) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == name
}

// isTag tells if the last node is the tag of a struct field.
func isTag(stack []ast.Node) bool {
	if len(stack) < 2 {
		return false
	}
	f, ok := stack[len(stack)-2].(*ast.Field)
	return ok && f.Tag == stack[len(stack)-1]
}

// inside tells if a call to name is around the last node.
func inside(stack []ast.Node, name string) bool {
	for _, n := range stack {
		if c, ok := n.(*ast.CallExpr); ok {
			if sel, ok := c.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == name {
				return true
			}
		}
	}
	return false
}

func calls(n ast.Node, name string) bool {
	found := false
	ast.Inspect(n, func(x ast.Node) bool {
		if c, ok := x.(*ast.CallExpr); ok {
			if sel, ok := c.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == name {
				found = true
			}
		}
		return !found
	})
	return found
}

// changes finds calls in a page that change data.
func changes(fl *ast.FuncLit, found func(gotoken.Pos, string)) {
	ast.Inspect(fl.Body, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			if sel, ok := c.Fun.(*ast.SelectorExpr); ok {
				switch sel.Sel.Name {
				case "Add", "Change", "Remove":
					if len(c.Args) >= 2 && isIdent(c.Args[0], "c") {
						found(c.Pos(), sel.Sel.Name)
					}
				case "Exec":
					if isIdent(sel.X, "c") {
						found(c.Pos(), "c.Exec")
					}
				}
			}
		}
		return true
	})
}

// sqlOn tells if SQL text reads or changes a table.
func sqlOn(s, table string) bool {
	re := regexp.MustCompile(`(?i)\b(from|join|update|into)\s+["` + "`" + `]?` + regexp.QuoteMeta(table) + `\b`)
	return re.MatchString(s)
}

var (
	rangeStart = regexp.MustCompile(`\{\{-?\s*range\b`)
	rangeEnd   = regexp.MustCompile(`\{\{-?\s*end\b`)
)

// templateRules finds a range in a template whose element has no data-key.
func templateRules(a *appCode) []finding {
	var out []finding
	filepath.WalkDir(a.dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".html") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		src := string(b)
		for _, m := range rangeStart.FindAllStringIndex(src, -1) {
			rest := src[m[1]:]
			end := rangeEnd.FindStringIndex(rest)
			body := rest
			if end != nil {
				body = rest[:end[0]]
			}
			if strings.Contains(body, "<") && !strings.Contains(body, "data-key") && !strings.Contains(body, "{{template") {
				rel, _ := filepath.Rel(a.dir, path)
				line := strings.Count(src[:m[0]], "\n") + 1
				out = append(out, finding{fmt.Sprintf("%s:%d", rel, line), "Each repeated element needs data-key=\"{{.ID}}\", so a live page can update it."})
			}
		}
		return nil
	})
	return out
}
