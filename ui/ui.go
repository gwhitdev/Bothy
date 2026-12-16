// Package ui has accessible parts for a page. Each part is a Go function that
// returns HTML. The parts use native elements, so the keyboard and the screen
// reader work as the browser defines.
package ui

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"bothy/h"
)

// Tone is the meaning of a part. The text must also say the meaning, because
// some people do not see the color.
type Tone string

const (
	Neutral Tone = "neutral"
	Info    Tone = "info"
	Good    Tone = "good"
	Warn    Tone = "warn"
	Bad     Tone = "bad"
)

// Head is the top of a page: the title, and buttons for the whole page.
func Head(title string, actions ...any) h.Node {
	return h.Div(h.Class("head"), h.H1(title), h.If(len(actions) > 0, h.Div(h.Class("row"), h.Group(actions...))))
}

// Card groups things that belong together. The title can be "".
func Card(title string, body ...any) h.Node {
	return h.Section(h.Class("card"), h.If(title != "", h.H2(title)), h.Group(body...))
}

// Columns puts its parts side by side when there is space.
func Columns(parts ...any) h.Node { return h.Div(h.Class("columns"), h.Group(parts...)) }

// Row puts its parts on one line. They wrap when the space ends.
func Row(parts ...any) h.Node { return h.Div(h.Class("row"), h.Group(parts...)) }

// Stack puts its parts below each other with equal space.
func Stack(parts ...any) h.Node { return h.Div(h.Class("stack"), h.Group(parts...)) }

// LinkButton is a link that looks like a button. Use it to go to a page.
func LinkButton(href, text string) h.Node { return h.Link(h.Class("button"), h.Href(href), text) }

// Badge is a short status, such as "Paid".
func Badge(t Tone, text string) h.Node { return h.Span(h.Class("badge "+string(t)), text) }

// Alert is a message in the page. Put the action that corrects the problem in
// the body.
func Alert(t Tone, title string, body ...any) h.Node {
	return h.Div(h.Class("alert "+string(t)), h.A("role", "note"), h.Strong(title), h.Div(h.Group(body...)))
}

// Empty shows when a list has no items.
func Empty(title, text string, action ...any) h.Node {
	return h.Div(h.Class("empty"), h.P(h.Strong(title)), h.P(text), h.Group(action...))
}

// Stat is one number with its name.
type Stat struct{ Name, Value, Note string }

// Stats shows some numbers as one group.
func Stats(list ...Stat) h.Node {
	return h.Dl(h.Class("stats"), h.Each(list, func(s Stat) h.Node {
		return h.Div(h.Dt(s.Name), h.Dd(h.Strong(s.Value), h.If(s.Note != "", h.Span(s.Note))))
	}))
}

// Pair is a name and a value.
type Pair struct {
	Name  string
	Value any
}

// Facts shows names and values in two columns.
func Facts(list ...Pair) h.Node {
	return h.Dl(h.Class("facts"), h.Each(list, func(p Pair) h.Node { return h.Group(h.Dt(p.Name), h.Dd(p.Value)) }))
}

// Dialog is a window above the page. It opens with OpenButton. Escape closes
// it, and the focus goes back to the button.
func Dialog(id, title string, body ...any) h.Node {
	args := []any{h.ID(id), h.A("aria-labelledby", id+"-title"), h.A("closedby", "any")}
	var rest []any
	for _, b := range body {
		if _, ok := b.(h.Attr); ok {
			args = append(args, b)
		} else {
			rest = append(rest, b)
		}
	}
	return h.El("dialog", append(args,
		h.Div(h.Class("bar"), h.H2(h.ID(id+"-title"), title),
			h.El("button", h.A("type", "button"), h.Class("close"), h.A("command", "close"), h.A("commandfor", id), h.A("aria-label", "Close"), "×")),
		h.Group(rest...))...)
}

// OpenButton opens the Dialog with this id.
func OpenButton(id, text string, attrs ...any) h.Node {
	return h.El("button", append([]any{h.A("type", "button"), h.A("command", "show-modal"), h.A("commandfor", id), h.A("aria-haspopup", "dialog"), text}, attrs...)...)
}

// Menu is a button that opens a list of links or forms.
func Menu(id, text string, items ...h.Node) h.Node {
	return h.Div(h.Class("menu"),
		h.El("button", h.A("type", "button"), h.Class("second"), h.A("popovertarget", id), text),
		h.Div(h.ID(id), h.A("popover", "auto"), h.Ul(h.Each(items, func(n h.Node) h.Node { return h.Li(n) }))))
}

// Help is a small "?" button that opens an explanation. It works with touch
// and with the keyboard, but a tooltip does not.
func Help(id, about string, text ...any) h.Node {
	return h.Span(h.Class("menu"),
		h.El("button", h.A("type", "button"), h.Class("ask"), h.A("popovertarget", id), h.A("aria-label", "Help: "+about), "?"),
		h.Span(h.ID(id), h.A("popover", "auto"), h.Class("note"), h.Group(text...)))
}

// Fold is one part of an Accordion.
type Fold struct {
	Title string
	Body  h.Node
	Open  bool
}

// Accordion is a list of parts that open and close.
func Accordion(folds ...Fold) h.Node {
	return h.Div(h.Class("accordion"), h.Each(folds, func(f Fold) h.Node {
		return h.Details(h.On("open", f.Open), h.Summary(f.Title), h.Div(f.Body))
	}))
}

// Tab is one part of Tabs.
type Tab struct {
	Title string
	Body  h.Node
}

// Tabs shows one part at a time. The arrow keys move between the tabs. Without
// JavaScript, all parts show below each other.
func Tabs(id, name string, tabs ...Tab) h.Node {
	var bar, panels []h.Node
	for i, t := range tabs {
		n := fmt.Sprintf("%s-%d", id, i)
		index := "-1"
		if i == 0 {
			index = "0"
		}
		bar = append(bar, h.El("button", h.A("type", "button"), h.A("role", "tab"), h.ID(n+"-tab"), h.A("aria-controls", n),
			h.A("aria-selected", strconv.FormatBool(i == 0)), h.A("tabindex", index), t.Title))
		panels = append(panels, h.Div(h.A("role", "tabpanel"), h.ID(n), h.A("aria-labelledby", n+"-tab"), h.A("tabindex", "0"), t.Body))
	}
	return h.Div(h.Class("tabs"), h.ID(id), h.Div(h.A("role", "tablist"), h.A("aria-label", name), bar), panels)
}

// NavLink is a link in a menu. It marks the page that the user is on.
func NavLink(now, href, text string) h.Node {
	if now == href || href != "/" && strings.HasPrefix(now, strings.TrimSuffix(href, "/")+"/") {
		return h.Link(h.Href(href), h.A("aria-current", "page"), text)
	}
	return h.Link(h.Href(href), text)
}

// Crumb is one step of Crumbs. The last one has no Href.
type Crumb struct{ Href, Text string }

// Crumbs shows where the page is in the app.
func Crumbs(list ...Crumb) h.Node {
	return h.Nav(h.Class("crumbs"), h.A("aria-label", "Breadcrumb"), h.Ol(h.Each(list, func(c Crumb) h.Node {
		if c.Href == "" {
			return h.Li(h.Span(h.A("aria-current", "page"), c.Text))
		}
		return h.Li(h.Link(h.Href(c.Href), c.Text))
	})))
}

// Pages links to the pages of a long list.
func Pages(name string, now, last int, href func(int) string) h.Node {
	var items []h.Node
	prev := 0
	for n := 1; n <= last; n++ {
		if n != 1 && n != last && (n < now-1 || n > now+1) {
			continue
		}
		if n > prev+1 {
			items = append(items, h.Li(h.A("aria-hidden", "true"), "…"))
		}
		prev = n
		if n == now {
			items = append(items, h.Li(h.Link(h.Href(href(n)), h.A("aria-current", "page"), h.A("aria-label", fmt.Sprintf("Page %d", n)), n)))
		} else {
			items = append(items, h.Li(h.Link(h.Href(href(n)), h.A("aria-label", fmt.Sprintf("Page %d", n)), n)))
		}
	}
	return h.Nav(h.Class("pages"), h.A("aria-label", "Pages: "+name), h.Ul(items))
}

// Progress shows how much of a task is complete.
func Progress(name string, done, total int) h.Node {
	total = max(total, 1)
	done = min(max(done, 0), total)
	return h.Div(h.Class("progress"), h.Span(h.Span(name), h.Span(fmt.Sprintf("%d of %d", done, total))),
		h.El("progress", h.A("value", strconv.Itoa(done)), h.A("max", strconv.Itoa(total)), h.A("aria-label", name)))
}

// Bar is one bar of a chart.
type Bar struct {
	Name  string
	Value float64
	Text  string // The value with its unit. The default is the number.
}

// Bars is a chart of amounts. It is a real table, so a screen reader can read
// each value.
func Bars(caption string, bars ...Bar) h.Node {
	top := 0.0
	for _, b := range bars {
		top = max(top, b.Value)
	}
	return h.Table(h.Class("bars"), h.El("caption", caption), h.Tbody(h.Each(bars, func(b Bar) h.Node {
		w := 0.0
		if top > 0 {
			w = max(b.Value, 0) / top * 100
		}
		text := b.Text
		if text == "" {
			text = strconv.FormatFloat(b.Value, 'f', -1, 64)
		}
		return h.Tr(h.Th(h.A("scope", "row"), b.Name),
			h.Td(h.El("svg", h.A("aria-hidden", "true"), h.El("rect", h.A("width", fmt.Sprintf("%.1f%%", w)), h.A("height", "100%"), h.A("rx", "2")))),
			h.Td(h.Class("num"), text))
	})))
}

// Skeleton is the gray shape of text that loads.
func Skeleton(lines int) h.Node {
	var s []h.Node
	for range lines {
		s = append(s, h.Span())
	}
	return h.Div(h.Class("skeleton"), h.Span(h.Class("hidden"), "Loading"), s)
}

// Avatar shows the first letters of a name. It is decoration: show the name too.
func Avatar(name string) h.Node {
	s := ""
	for i, w := range strings.Fields(name) {
		if i < 2 {
			r, _ := utf8.DecodeRuneInString(w)
			s += strings.ToUpper(string(r))
		}
	}
	return h.Span(h.Class("avatar"), h.A("aria-hidden", "true"), s)
}

// Time shows a date and time. The browser changes it to the local time zone.
func Time(t time.Time) h.Node {
	return h.Time(h.A("datetime", t.UTC().Format(time.RFC3339)), t.UTC().Format("2 January 2006, 15:04 UTC"))
}

// Hidden is text for a screen reader only.
func Hidden(text string) h.Node { return h.Span(h.Class("hidden"), text) }
