package bothy

import (
	"fmt"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"

	"bothy/h"
	"bothy/ui"
)

// Grid is a table view of the rows of T, with search, sort and pages. The state
// is in the address, so a user can share it and the Back button works. It also
// works without JavaScript.
type Grid[T any] struct {
	// Caption names the table for a screen reader. It is necessary.
	Caption string
	Columns []Column[T]
	// Search is the names of the text fields that the search box looks in.
	Search []string
	// Filter is an SQL condition that always applies, such as "owner = ?".
	Filter query
	Args   []any
	// Sort is the first order, such as "name", or "-created" for newest first.
	Sort    string
	PerPage int    // Default 20.
	Name    string // Necessary if a page has two grids.
	Empty   h.Node // Shows when there are no rows.
}

// Column is one column of a Grid.
type Column[T any] struct {
	Title string
	// Sort is the field that the header sorts by. If it is "", there is no sort.
	Sort   string
	Number bool // Aligns to the right.
	Cell   func(r Row[T]) any
}

// Grid shows the table. Give it the fields of Grid that you need.
func (t *Table[T]) Grid(c *Ctx, g Grid[T]) h.Node {
	if g.Caption == "" || len(g.Columns) == 0 {
		mistake("bothy: a grid needs a Caption and Columns")
	}
	if g.PerPage <= 0 {
		g.PerPage = 20
	}
	prefix := ""
	if g.Name != "" {
		prefix = g.Name + "."
	}
	q := c.r.URL.Query()
	link := func(set map[string]string) string {
		u := url.Values{}
		for k, v := range q {
			u[k] = v
		}
		u.Del("_now")
		for k, v := range set {
			u.Del(prefix + k)
			if v != "" {
				u.Set(prefix+k, v)
			}
		}
		if len(u) == 0 {
			return c.Path()
		}
		return c.Path() + "?" + u.Encode()
	}

	cond, args := string(g.Filter), append([]any{}, g.Args...)
	if cond == "" {
		cond = "1"
	}
	all := cond
	search := strings.TrimSpace(q.Get(prefix + "q"))
	if len(search) > 200 {
		search = search[:200]
	}
	if len(g.Search) > 0 && search != "" {
		var or []string
		like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search) + "%"
		for _, f := range g.Search {
			if t.column(f) == nil {
				mistake("bothy: table " + t.name + " has no field " + f)
			}
			or = append(or, fmt.Sprintf(`%q like ? escape '\'`, f))
			args = append(args, like)
		}
		cond = "(" + cond + ") and (" + strings.Join(or, " or ") + ")"
	}

	// Only a column of this grid can be the order. Other text is ignored.
	sort := g.Sort
	for _, x := range g.Columns {
		if x.Sort != "" && t.column(x.Sort) == nil {
			mistake("bothy: table " + t.name + " has no field " + x.Sort)
		}
		if s := q.Get(prefix + "sort"); x.Sort != "" && (s == x.Sort || s == "-"+x.Sort) {
			sort = s
		}
	}
	field, down := strings.CutPrefix(sort, "-")
	order := "rowid"
	if field != "" {
		x := t.column(field)
		if x == nil {
			mistake("bothy: table " + t.name + " has no field " + field)
		}
		order = fmt.Sprintf("%q", field)
		if x.kind == kText {
			order += " collate nocase"
		}
		if down {
			order += " desc"
		}
		order += ", rowid"
	}

	total, err := t.count(c, cond, args)
	stopIf(err)
	pages := max(1, (total+g.PerPage-1)/g.PerPage)
	page, _ := strconv.Atoi(q.Get(prefix + "page"))
	page = min(max(page, 1), pages)
	rows, err := t.rows(c, fmt.Sprintf("where %s order by %s limit %d offset %d", cond, order, g.PerPage, (page-1)*g.PerPage), args)
	stopIf(err)

	var box h.Node
	if len(g.Search) > 0 && (total > 0 || search != "") {
		var keep []h.Node
		for k, v := range q {
			if k != prefix+"q" && k != prefix+"page" && k != "_now" {
				keep = append(keep, h.El("input", h.A("type", "hidden"), h.A("name", k), h.A("value", v[0])))
			}
		}
		box = h.El("form", h.A("method", "get"), h.A("action", c.Path()), h.A("role", "search"), h.On("data-search", true), h.Class("search"), h.Key(prefix+"search"), keep,
			h.El("input", h.A("type", "search"), h.A("name", prefix+"q"), h.A("value", search), h.A("placeholder", "Search"),
				h.A("aria-label", "Search: "+g.Caption), h.A("autocomplete", "off")),
			h.El("button", h.A("type", "submit"), "Search"))
	}
	if total == 0 {
		body := g.Empty
		if search != "" {
			body = ui.Empty("No results", "Nothing matches “"+search+"”.", h.Link(h.Href(link(map[string]string{"q": "", "page": ""})), "Clear the search"))
		} else if n, _ := t.count(c, all, g.Args); body == nil || n > 0 {
			body = ui.Empty("Nothing here yet", "Items show here when you add them.")
		}
		return h.Div(h.Class("grid"), box, body)
	}
	var head []h.Node
	for _, x := range g.Columns {
		cell := []any{h.A("scope", "col")}
		if x.Number {
			cell = append(cell, h.Class("num"))
		}
		if x.Sort == "" {
			head = append(head, h.Th(append(cell, x.Title)...))
			continue
		}
		next, state := x.Sort, "none"
		if field == x.Sort {
			state = "ascending"
			next = "-" + x.Sort
			if down {
				state, next = "descending", x.Sort
			}
		}
		head = append(head, h.Th(append(cell, h.A("aria-sort", state), h.Link(h.Href(link(map[string]string{"sort": next, "page": ""})), x.Title))...))
	}
	body := h.Each(rows, func(r Row[T]) h.Node {
		var cells []h.Node
		for _, x := range g.Columns {
			if x.Number {
				cells = append(cells, h.Td(h.Class("num"), h.A("data-title", x.Title), x.Cell(r)))
			} else {
				cells = append(cells, h.Td(h.A("data-title", x.Title), x.Cell(r)))
			}
		}
		return h.Tr(h.Key(r.ID), cells)
	})
	from := (page-1)*g.PerPage + 1
	return h.Div(h.Class("grid"), box,
		h.Div(h.Class("scroll"), h.A("tabindex", "0"), h.A("role", "region"), h.A("aria-label", g.Caption),
			h.Table(h.El("caption", h.Class("hidden"), g.Caption), h.Thead(h.Tr(head)), h.Tbody(body))),
		h.Div(h.Class("foot"), h.P(h.A("role", "status"), fmt.Sprintf("%d to %d of %d", from, from+len(rows)-1, total)),
			h.If(pages > 1, ui.Pages(g.Caption, page, pages, func(n int) string { return link(map[string]string{"page": strconv.Itoa(n)}) }))))
}

// refInfo lets a form show the rows of a linked table as a list.
// checkRefs stops the app if a form has a field with ref to a table that gives
// no choices. A person cannot type the ID of a row. A program can, so an
// action with MachinesOnly needs no choices.
func (a *App) checkRefs() {
	for _, x := range a.order {
		if x.machinesOnly {
			continue
		}
		for _, f := range x.fields {
			if f.ref != "" && !f.Computed && a.refs[f.ref] == nil {
				mistakeAt(x.at, "bothy: "+x.name+"."+f.Name+" has ref to the table "+f.ref+", but that table gives no choices for a form. Call Choices on it, or make it with Manage")
			}
		}
	}
}

// refInfo is what Table.Choices gives to a field with ref to the table.
type refInfo struct {
	who     Policy
	show    *RouteFor[RowRef] // The page for one row. It can be nil.
	choices func(c *Ctx) []Choice
	label   func(c *Ctx, id string) string
}

type changeOf[T any] struct {
	ID   string `max:"40"`
	Data T      `inline:""`
}
type onlyID struct {
	ID string `max:"40"`
}

// Managed is the result of Manage: the table, and the handles of its pages.
// It has all methods of Table, such as Count and Where.
type Managed[T any] struct {
	*Table[T]
	List *Route            // The list, such as /trips.
	Show *RouteFor[RowRef] // One item, such as /trips/{id}.
}

// RowRef is the parameter of a page for one row, such as /trips/{id}.
type RowRef struct {
	ID string `max:"40"`
}
type findRows struct {
	Search string `optional:"" max:"200" help:"Text to look for. Leave it out to get all items."`
	Page   int    `optional:"" min:"1" help:"The first page is 1. A page has 50 items."`
}
type foundRows[T any] struct {
	Items []Row[T] `json:"items"`
	Total int      `json:"total"`
	Pages int      `json:"pages"`
}

// Manage makes a full section of an app from one struct: a table, a page with
// search and sort, a page for each item, and the actions list, add, change and
// remove. The actions are also API calls and MCP tools. A program must ask a
// person before it removes an item.
//
// For a type Project the actions are list_projects, add_project,
// change_project and remove_project, when the table name is "projects".
//
// The result is the table, with the handles of the list and of the page for
// one item. Use List in App.Menu, and Show to link to one item.
func Manage[T any](a *App, path, title, table string, who Policy) *Managed[T] {
	who.mustBeSet("section " + title)
	t := OpenTable[T](a, table)
	typ := reflect.TypeFor[T]()
	one := snake(typ.Name())
	noun := strings.ToLower(words(one))
	fields := fieldsOf("add_"+one, typ)
	name := t.titleColumn()
	label := t.rowLabel
	var search []string
	for _, x := range t.cols {
		if x.kind == kText && x.ref == "" && !x.private {
			search = append(search, x.name)
		}
	}
	// cell shows one value. It resolves a link if the user can see that table.
	cell := func(c *Ctx, f *field, r Row[T]) any {
		v := reflect.ValueOf(r.Data).FieldByIndex(f.index).Interface()
		switch v := v.(type) {
		case bool:
			if v {
				return "Yes"
			}
			return "No"
		case string:
			if ref := a.refs[f.ref]; f.ref != "" && v != "" && ref != nil && ref.who.allows(c) {
				if ref.show == nil {
					return ref.label(c, v)
				}
				return ref.show.Link(c, RowRef{v}, ref.label(c, v))
			}
			if f.Options != nil && v != "" {
				return ui.Badge(ui.Neutral, v)
			}
			if f.Kind == "url" && v != "" {
				return h.Link(h.Href(v), h.A("rel", "noreferrer"), v)
			}
		}
		return v
	}

	Action(a, "list_"+table, "List the "+strings.ToLower(title)+". You can search them.", who, func(c *Ctx, in findRows) (foundRows[T], error) {
		cond, args := "1", []any{}
		if in.Search != "" && len(search) > 0 {
			var or []string
			for _, f := range search {
				or = append(or, fmt.Sprintf("instr(lower(%q), lower(?)) > 0", f))
				args = append(args, in.Search)
			}
			cond = strings.Join(or, " or ")
		}
		n, err := t.count(c, cond, args)
		if err != nil {
			return foundRows[T]{}, err
		}
		rows, err := t.rows(c, fmt.Sprintf("where %s order by rowid limit 50 offset %d", cond, 50*(max(in.Page, 1)-1)), args)
		return foundRows[T]{rows, n, (n + 49) / 50}, err
	}, ReadOnly(), MachinesOnly())

	add := Action(a, "add_"+one, "Add one "+noun+".", who, func(c *Ctx, in T) (Row[T], error) {
		r, err := t.Add(c, in)
		if err == nil {
			c.Toast("Added “" + label(r) + "”.")
		}
		return r, err
	})
	change := Action(a, "change_"+one, "Change one "+noun+". Send all fields. An optional field that you leave out becomes empty.", who,
		func(c *Ctx, in changeOf[T]) (Row[T], error) {
			r, err := t.Change(c, in.ID, func(v *T) error { *v = in.Data; return nil })
			if err == nil {
				c.Toast("Saved “" + label(r) + "”.")
			}
			return r, err
		})
	remove := Action(a, "remove_"+one, "Remove one "+noun+".", who, func(c *Ctx, in onlyID) (Row[T], error) {
		r, err := t.Remove(c, in.ID)
		if err == nil {
			c.Toast("Removed “" + label(r) + "”.")
			c.GoTo(path)
		}
		return r, err
	}, AskHuman(func(c *Ctx, in onlyID) string {
		r, ok := t.Get(c, in.ID)
		if !ok {
			return "Remove a " + noun + " that does not exist now."
		}
		return "Remove “" + label(r) + "” from " + strings.ToLower(title) + "."
	}))

	m := &Managed[T]{Table: t}
	m.List = a.Page(path, title, who, func(c *Ctx) (h.Node, error) {
		var cols []Column[T]
		for _, f := range fields {
			x := findColumn(t.cols, f.Name)
			if x.private || f.Kind == "long" || f.Kind == "secret" || len(cols) == 6 {
				continue
			}
			sort := f.Name
			if f.ref != "" {
				sort = ""
			}
			cols = append(cols, Column[T]{Title: f.Label, Sort: sort, Number: f.Kind == "integer" || f.Kind == "number", Cell: func(r Row[T]) any {
				if f.Name == name {
					return m.Show.Link(c, RowRef{r.ID}, label(r))
				}
				return cell(c, f, r)
			}})
		}
		if name == "id" {
			cols = append([]Column[T]{{Title: "Item", Cell: func(r Row[T]) any { return m.Show.Link(c, RowRef{r.ID}, "Open") }}}, cols...)
		}
		return h.Group(ui.Head(title, c.DialogForm("Add "+noun, add, FormClass("stack"))),
			t.Grid(c, Grid[T]{Caption: title, Columns: cols, Search: search,
				Empty: ui.Empty("No "+strings.ToLower(title)+" yet", "Use “Add "+noun+"” to make the first one.")})), nil
	})
	m.Show = PageFor(a, path+"/{id}", title, who, func(c *Ctx, p RowRef) (h.Node, error) {
		r, ok := t.Get(c, p.ID)
		if !ok {
			return nil, Fail(404, "This "+noun+" does not exist.")
		}
		c.Title(label(r))
		opts := []FormOption{Fix("id", r.ID), Button("Save changes")}
		for _, f := range fields {
			if f.Computed {
				continue
			}
			opts = append(opts, Fill(f.Name, fmt.Sprint(reflect.ValueOf(r.Data).FieldByIndex(f.index).Interface())))
		}
		return h.Group(ui.Crumbs(ui.Crumb{Href: path, Text: title}, ui.Crumb{Text: label(r)}),
			ui.Head(label(r), c.DialogForm("Remove", remove, Fix("id", r.ID), Button("Remove "+noun), FormClass("danger"), Say("Remove “"+label(r)+"”? You cannot undo this."))),
			ui.Card("", c.Form(change, opts...)),
			h.P(h.Class("quiet"), "Added ", ui.Time(r.Created))), nil
	})
	t.Choices(who, m.Show)
	return m
}

// Ago is the time since t in words, such as "3 hours ago".
func Ago(t time.Time) string {
	d := time.Since(t)
	for _, u := range []struct {
		d time.Duration
		s string
	}{{24 * time.Hour, "day"}, {time.Hour, "hour"}, {time.Minute, "minute"}} {
		if n := int(d / u.d); n == 1 {
			return "1 " + u.s + " ago"
		} else if n > 1 {
			return fmt.Sprintf("%d %ss ago", n, u.s)
		}
	}
	return "just now"
}
