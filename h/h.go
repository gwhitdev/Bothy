// Package h builds HTML with Go functions. All text and attribute values are
// escaped. Pass strings, Nodes, Attrs, slices of Nodes, numbers or nil.
package h

import (
	"bytes"
	"fmt"
	"html"
	"regexp"
	"strings"
)

// Node is a piece of HTML that is safe to send.
type Node interface{ Render(b *bytes.Buffer) }

type text string
type raw string
type group []Node
type element struct {
	tag   string
	attrs []Attr
	kids  []Node
}

// Attr is one HTML attribute. Make one with A or On.
type Attr struct {
	name, value string
	bare, skip  bool
}

var (
	goodName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	void     = map[string]bool{"area": true, "base": true, "br": true, "col": true, "hr": true, "img": true, "input": true, "link": true, "meta": true, "source": true, "wbr": true}
	urlAttr  = map[string]bool{"href": true, "src": true, "action": true, "formaction": true, "poster": true}
)

func (t text) Render(b *bytes.Buffer) { b.WriteString(html.EscapeString(string(t))) }
func (t raw) Render(b *bytes.Buffer)  { b.WriteString(string(t)) }
func (g group) Render(b *bytes.Buffer) {
	for _, n := range g {
		n.Render(b)
	}
}
func (e element) Render(b *bytes.Buffer) {
	b.WriteByte('<')
	b.WriteString(e.tag)
	for _, a := range e.attrs {
		if a.skip {
			continue
		}
		b.WriteByte(' ')
		b.WriteString(a.name)
		if !a.bare {
			b.WriteString(`="`)
			b.WriteString(html.EscapeString(a.value))
			b.WriteByte('"')
		}
	}
	b.WriteByte('>')
	if void[e.tag] {
		return
	}
	for _, k := range e.kids {
		k.Render(b)
	}
	b.WriteString("</" + e.tag + ">")
}

// A makes an attribute. It panics on inline script and inline style, because
// the framework blocks both. It replaces an unsafe URL with "#blocked".
func A(name, value string) Attr {
	if !goodName.MatchString(name) || strings.HasPrefix(name, "on") || name == "style" || name == "srcdoc" {
		panic("h: attribute not allowed: " + name)
	}
	if urlAttr[name] && !safeURL(value) {
		value = "#blocked"
	}
	return Attr{name: name, value: value}
}

// On makes an attribute with no value, such as "checked", when ok is true.
func On(name string, ok bool) Attr {
	a := A(name, "")
	a.bare, a.skip = true, !ok
	return a
}

func safeURL(u string) bool {
	u = strings.Map(func(r rune) rune {
		if r <= ' ' {
			return -1
		}
		return r
	}, u)
	i := strings.IndexAny(u, ":/?#")
	if i < 0 || u[i] != ':' {
		return true
	}
	switch strings.ToLower(u[:i]) {
	case "http", "https", "mailto", "tel":
		return true
	}
	return false
}

// El makes any element. Use it for a tag that has no function of its own.
func El(tag string, args ...any) Node {
	if !goodName.MatchString(tag) {
		panic("h: bad tag: " + tag)
	}
	e := element{tag: tag}
	for _, a := range args {
		if at, ok := a.(Attr); ok {
			e.attrs = append(e.attrs, at)
		} else if n := toNode(a); n != nil {
			e.kids = append(e.kids, n)
		}
	}
	return e
}

func toNode(a any) Node {
	switch v := a.(type) {
	case nil:
		return nil
	case Node:
		return v
	case string:
		return text(v)
	case []Node:
		g := group{}
		for _, n := range v {
			if n != nil {
				g = append(g, n)
			}
		}
		return g
	case Attr:
		panic("h: an attribute must be inside an element")
	default:
		return text(fmt.Sprint(v))
	}
}

// Group joins nodes with no element around them.
func Group(args ...any) Node {
	g := group{}
	for _, a := range args {
		if n := toNode(a); n != nil {
			g = append(g, n)
		}
	}
	return g
}

// Each makes one node for each item.
func Each[T any](items []T, f func(T) Node) Node {
	g := group{}
	for _, it := range items {
		if n := f(it); n != nil {
			g = append(g, n)
		}
	}
	return g
}

// If returns the node when ok is true. The node is built in both cases.
func If(ok bool, n Node) Node {
	if ok {
		return n
	}
	return nil
}

// Unsafe sends HTML with no escape. Never give it text from a user.
func Unsafe(s string) Node { return raw(s) }

func Class(v string) Attr { return A("class", v) }
func ID(v string) Attr    { return A("id", v) }
func Href(v string) Attr  { return A("href", v) }

// Key tells the browser which row is which when a live page changes.
func Key(v string) Attr { return A("data-key", v) }

func Link(args ...any) Node       { return El("a", args...) }
func Div(args ...any) Node        { return El("div", args...) }
func Span(args ...any) Node       { return El("span", args...) }
func P(args ...any) Node          { return El("p", args...) }
func H1(args ...any) Node         { return El("h1", args...) }
func H2(args ...any) Node         { return El("h2", args...) }
func H3(args ...any) Node         { return El("h3", args...) }
func Ul(args ...any) Node         { return El("ul", args...) }
func Ol(args ...any) Node         { return El("ol", args...) }
func Li(args ...any) Node         { return El("li", args...) }
func Strong(args ...any) Node     { return El("strong", args...) }
func Em(args ...any) Node         { return El("em", args...) }
func Small(args ...any) Node      { return El("small", args...) }
func Code(args ...any) Node       { return El("code", args...) }
func Pre(args ...any) Node        { return El("pre", args...) }
func Table(args ...any) Node      { return El("table", args...) }
func Thead(args ...any) Node      { return El("thead", args...) }
func Tbody(args ...any) Node      { return El("tbody", args...) }
func Tr(args ...any) Node         { return El("tr", args...) }
func Th(args ...any) Node         { return El("th", args...) }
func Td(args ...any) Node         { return El("td", args...) }
func Section(args ...any) Node    { return El("section", args...) }
func Article(args ...any) Node    { return El("article", args...) }
func Header(args ...any) Node     { return El("header", args...) }
func Footer(args ...any) Node     { return El("footer", args...) }
func Main(args ...any) Node       { return El("main", args...) }
func Nav(args ...any) Node        { return El("nav", args...) }
func Aside(args ...any) Node      { return El("aside", args...) }
func Img(args ...any) Node        { return El("img", args...) }
func Br(args ...any) Node         { return El("br", args...) }
func Hr(args ...any) Node         { return El("hr", args...) }
func Label(args ...any) Node      { return El("label", args...) }
func Time(args ...any) Node       { return El("time", args...) }
func Details(args ...any) Node    { return El("details", args...) }
func Summary(args ...any) Node    { return El("summary", args...) }
func Dl(args ...any) Node         { return El("dl", args...) }
func Dt(args ...any) Node         { return El("dt", args...) }
func Dd(args ...any) Node         { return El("dd", args...) }
func Blockquote(args ...any) Node { return El("blockquote", args...) }
