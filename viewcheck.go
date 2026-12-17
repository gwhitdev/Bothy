package bothy

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	tparse "text/template/parse"

	"bothy/ui"
)

// checkViews reads the parse tree of each template, and checks each name that
// is a constant: actions, fields, template files, parts, paths and tones. It
// runs when the app starts, after all declarations. A name that is not a
// constant cannot be checked. checkViews returns it, for "describe".
func (a *App) checkViews(v *views) (unchecked []string, err error) {
	k := &viewCheck{app: a, v: v, seen: map[string]bool{}}
	for _, name := range sortedKeys(v.pages) {
		set := v.pages[name].base
		for _, t := range set.Templates() {
			if t.Tree == nil || t.Tree.Root == nil {
				continue
			}
			k.lookup = func(n string) bool { return set.Lookup(n) != nil }
			k.tree = t.Tree
			k.list(t.Tree.Root)
		}
	}
	if len(k.wrong) > 0 {
		return k.unchecked, errors.New(strings.Join(k.wrong, "\n"))
	}
	return k.unchecked, nil
}

type viewCheck struct {
	app       *App
	v         *views
	tree      *tparse.Tree
	lookup    func(name string) bool
	seen      map[string]bool // Parts are in each page. Say each message one time.
	wrong     []string
	unchecked []string
}

// at is the place of a node, such as "views/home.html:3:12".
func (k *viewCheck) at(n tparse.Node) string {
	loc, _ := k.tree.ErrorContext(n)
	if k.v.folder != "" && k.v.folder != "." {
		loc = k.v.folder + "/" + loc
	}
	return loc
}

func (k *viewCheck) fail(n tparse.Node, msg string) {
	s := "bothy: " + k.at(n) + ": " + msg
	if !k.seen[s] {
		k.seen[s] = true
		k.wrong = append(k.wrong, s)
	}
}

func (k *viewCheck) skip(n tparse.Node, what string) {
	s := k.at(n) + ": " + what
	if !k.seen[s] {
		k.seen[s] = true
		k.unchecked = append(k.unchecked, s)
	}
}

func (k *viewCheck) list(l *tparse.ListNode) {
	if l == nil {
		return
	}
	for _, n := range l.Nodes {
		k.node(n)
	}
}

func (k *viewCheck) node(n tparse.Node) {
	switch n := n.(type) {
	case *tparse.ActionNode:
		k.pipe(n.Pipe)
	case *tparse.IfNode:
		k.pipe(n.Pipe)
		k.list(n.List)
		k.list(n.ElseList)
	case *tparse.RangeNode:
		k.pipe(n.Pipe)
		k.list(n.List)
		k.list(n.ElseList)
	case *tparse.WithNode:
		k.pipe(n.Pipe)
		k.list(n.List)
		k.list(n.ElseList)
	case *tparse.TemplateNode:
		if !k.lookup(n.Name) {
			k.fail(n, "there is no template "+n.Name)
		}
		k.pipe(n.Pipe)
	case *tparse.ListNode:
		k.list(n)
	}
}

func (k *viewCheck) pipe(p *tparse.PipeNode) {
	if p == nil {
		return
	}
	for _, c := range p.Cmds {
		k.command(c, nil)
	}
}

// command checks one call. act is the action of the form around it, for fix
// and fill.
func (k *viewCheck) command(c *tparse.CommandNode, act *action) {
	fn, _ := c.Args[0].(*tparse.IdentifierNode)
	arg := func(i int) (string, bool) {
		if i >= len(c.Args) {
			return "", false
		}
		s, ok := c.Args[i].(*tparse.StringNode)
		if !ok {
			return "", false
		}
		return s.Text, true
	}
	nameAt := -1
	switch {
	case fn == nil:
	case fn.Ident == "form":
		nameAt = 1
	case fn.Ident == "dialog":
		nameAt = 2
	case fn.Ident == "fix" || fn.Ident == "fill":
		field, ok := arg(1)
		switch {
		case act == nil:
		case !ok:
			k.skip(c, fn.Ident+" with a field that is not a constant")
		case act.field(field) == nil || act.field(field).Computed:
			k.fail(c, "action "+act.name+" has no field "+field+" that a form can set")
		}
	case fn.Ident == "part" || fn.Ident == "later":
		if name, ok := arg(1); ok && !actionName.MatchString(name) {
			k.fail(c, "a part name must look like monthly_totals: "+name)
		}
		if file, ok := arg(2); !ok {
			k.skip(c, fn.Ident+" with a file that is not a constant")
		} else if k.v.pages[file] == nil {
			k.fail(c, "there is no template "+file)
		}
	case fn.Ident == "href":
		pattern, ok := arg(1)
		if !ok {
			k.skip(c, "href with a path that is not a constant")
			break
		}
		names, found := k.app.pagePattern(pattern)
		if !found {
			k.fail(c, "href "+pattern+": there is no page with this path")
		} else if len(c.Args)-2 != len(names) {
			k.fail(c, fmt.Sprintf("href %s needs %d values, not %d", pattern, len(names), len(c.Args)-2))
		}
	case fn.Ident == "badge":
		if tone, ok := arg(1); ok && !slices.Contains([]ui.Tone{ui.Neutral, ui.Info, ui.Good, ui.Warn, ui.Bad}, ui.Tone(tone)) {
			k.fail(c, "badge does not know the tone "+tone)
		}
	}
	var inner *action
	if nameAt > 0 {
		name, ok := arg(nameAt)
		switch x := k.app.actions[name]; {
		case !ok:
			k.skip(c, fn.Ident+" with an action that is not a constant")
		case x == nil:
			k.fail(c, fn.Ident+" "+name+": there is no such action")
		case x.machinesOnly:
			k.fail(c, fn.Ident+" "+name+": no form, because the action has MachinesOnly")
		default:
			inner = x
		}
	}
	for _, a := range c.Args[1:] {
		if p, ok := a.(*tparse.PipeNode); ok {
			for _, cmd := range p.Cmds {
				k.command(cmd, inner)
			}
		}
	}
}

// pagePattern finds a declared page by its path, and gives the names in its
// braces, in order.
func (a *App) pagePattern(pattern string) (names []string, found bool) {
	for _, p := range a.pages {
		if p.Path != pattern {
			continue
		}
		for _, m := range paramPattern.FindAllString(pattern, -1) {
			if name, _ := paramName(m); name != "$" {
				names = append(names, name)
			}
		}
		return names, true
	}
	return nil, false
}

// href makes an address from the path of a page and its values, in order.
func (a *App) href(pattern string, values []any) (string, error) {
	names, found := a.pagePattern(pattern)
	if !found {
		return "", fmt.Errorf("href %s: there is no page with this path", pattern)
	}
	if len(values) != len(names) {
		return "", fmt.Errorf("href %s needs %d values, not %d", pattern, len(names), len(values))
	}
	i := 0
	var err error
	path := paramPattern.ReplaceAllStringFunc(pattern, func(m string) string {
		name, rest := paramName(m)
		if name == "$" {
			return ""
		}
		s := fmt.Sprint(values[i])
		i++
		if s == "" {
			err = fmt.Errorf("href %s needs a value for %s", pattern, name)
		}
		if rest {
			parts := strings.Split(s, "/")
			for j := range parts {
				parts[j] = url.PathEscape(parts[j])
			}
			return strings.Join(parts, "/")
		}
		return url.PathEscape(s)
	})
	return path, err
}
