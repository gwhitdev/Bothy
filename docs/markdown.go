package main

import (
	"regexp"
	"strings"
	"unicode"

	"bothy/h"
)

// This file changes the Markdown of this folder to HTML. It knows only the
// parts of Markdown that the documentation uses.

type section struct {
	Level       int
	Title, Slug string
	Lines       []string
	Text        string // For the search.
}

type page struct {
	Name, Title string
	Sections    []section
}

var (
	heading = regexp.MustCompile(`^(#{1,4}) (.+)$`)
	item    = regexp.MustCompile(`^( *)(- |\d+\. )(.*)$`)
	inlines = regexp.MustCompile("`([^`]+)`" + `|\*\*([^*]+)\*\*|\[([^\]]+)\]\(([^)]+)\)|<(https?://[^>]+)>`)
	plain   = regexp.MustCompile(`\]\([^)]+\)|[` + "`" + `\[*|]|^> \[!\w+\]|^> ?|^#+ |^\|[-|]+$`)
)

// slug makes the same anchor as GitHub.
func slug(title string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == ' ':
			return '-'
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
			return unicode.ToLower(r)
		}
		return -1
	}, title)
}

func parse(name, md string) page {
	p := page{Name: name}
	var s *section
	fence := false
	for _, l := range strings.Split(strings.TrimSpace(md), "\n") {
		if strings.HasPrefix(l, "```") {
			fence = !fence
		}
		if m := heading.FindStringSubmatch(l); m != nil && !fence {
			p.Sections = append(p.Sections, section{Level: len(m[1]), Title: m[2], Slug: slug(m[2])})
			s = &p.Sections[len(p.Sections)-1]
			if len(m[1]) == 1 {
				p.Title = m[2]
			}
			continue
		}
		if s != nil {
			s.Lines = append(s.Lines, l)
		}
	}
	for i := range p.Sections {
		if i > 0 { // The first section is the list of contents.
			var words []string
			for _, l := range p.Sections[i].Lines {
				if strings.HasPrefix(l, "|---") || strings.HasPrefix(l, "```") {
					continue
				}
				words = append(words, strings.Fields(plain.ReplaceAllString(l, " "))...)
			}
			p.Sections[i].Text = strings.Join(words, " ")
		}
	}
	return p
}

// contents is the list of links at the top of a page.
func (p page) contents() string {
	var b strings.Builder
	for _, s := range p.Sections {
		if s.Level == 2 || s.Level == 3 {
			b.WriteString(strings.Repeat("    ", s.Level-2) + "- [" + s.Title + "](#" + s.Slug + ")\n")
		}
	}
	return b.String()
}

func (p page) html() h.Node {
	var out []h.Node
	for _, s := range p.Sections {
		tag := []string{"h1", "h2", "h3", "h4"}[s.Level-1]
		if s.Level == 1 {
			out = append(out, h.H1(s.Title))
		} else {
			out = append(out, h.El(tag, h.ID(s.Slug), h.Link(h.Href("#"+s.Slug), s.Title)))
		}
		out = append(out, blocks(s.Lines)...)
	}
	return h.Group(out)
}

func blocks(lines []string) []h.Node {
	var out []h.Node
	for i := 0; i < len(lines); {
		l := lines[i]
		take := func(ok func(string) bool) []string {
			from := i
			for i < len(lines) && ok(lines[i]) {
				i++
			}
			return lines[from:i]
		}
		switch {
		case strings.TrimSpace(l) == "":
			i++
		case strings.HasPrefix(l, "```"):
			i++
			code := take(func(s string) bool { return s != "```" })
			i++
			lang := strings.TrimPrefix(l, "```")
			out = append(out, h.Div(h.Class("sample"),
				h.Pre(h.A("tabindex", "0"), h.A("role", "group"), h.A("aria-label", "Code sample"), h.Code(highlight(lang, strings.Join(code, "\n")))),
				h.El("button", h.A("type", "button"), h.Class("second"), h.On("data-copy", true), "Copy")))
		case strings.HasPrefix(l, ">"):
			quote := take(func(s string) bool { return strings.HasPrefix(s, ">") })
			class, title := "info", "Note"
			if strings.Contains(quote[0], "WARNING") {
				class, title = "warn", "Warning"
			}
			var text []string
			for _, q := range quote[1:] {
				text = append(text, strings.TrimSpace(strings.TrimPrefix(q, ">")))
			}
			out = append(out, h.Div(h.Class("alert "+class), h.A("role", "note"), h.Strong(title), h.Div(h.P(inline(strings.Join(text, " "))))))
		case strings.HasPrefix(l, "|"):
			out = append(out, table(take(func(s string) bool { return strings.HasPrefix(s, "|") })))
		case item.MatchString(l):
			out = append(out, list(take(func(s string) bool { return item.MatchString(s) })))
		default:
			text := take(func(s string) bool {
				return s != "" && !strings.HasPrefix(s, "```") && !strings.HasPrefix(s, "|") && !strings.HasPrefix(s, ">") && !item.MatchString(s)
			})
			out = append(out, h.P(inline(strings.Join(text, " "))))
		}
	}
	return out
}

func list(lines []string) h.Node {
	first := item.FindStringSubmatch(lines[0])
	var items []h.Node
	for i := 0; i < len(lines); {
		m := item.FindStringSubmatch(lines[i])
		i++
		from := i
		for i < len(lines) && len(item.FindStringSubmatch(lines[i])[1]) > len(first[1]) {
			i++
		}
		var sub h.Node
		if i > from {
			sub = list(lines[from:i])
		}
		items = append(items, h.Li(inline(m[3]), sub))
	}
	if first[2] == "- " {
		return h.Ul(items)
	}
	return h.Ol(items)
}

func table(lines []string) h.Node {
	row := func(l, tag string) h.Node {
		var cells []h.Node
		for _, c := range strings.Split(strings.Trim(l, "|"), "|") {
			if tag == "th" {
				cells = append(cells, h.Th(h.A("scope", "col"), inline(strings.TrimSpace(c))))
			} else {
				cells = append(cells, h.Td(inline(strings.TrimSpace(c))))
			}
		}
		return h.Tr(cells)
	}
	return h.Div(h.Class("scroll"), h.A("tabindex", "0"), h.A("role", "group"), h.A("aria-label", "Table"),
		h.Table(h.Thead(row(lines[0], "th")), h.Tbody(h.Each(lines[2:], func(l string) h.Node { return row(l, "td") }))))
}

func inline(s string) h.Node {
	var out []h.Node
	at := 0
	for _, m := range inlines.FindAllStringSubmatchIndex(s, -1) {
		out = append(out, h.Group(s[at:m[0]]))
		at = m[1]
		part := func(n int) string { return s[m[2*n]:m[2*n+1]] }
		switch {
		case m[2] >= 0:
			out = append(out, h.Code(part(1)))
		case m[4] >= 0:
			out = append(out, h.Strong(part(2)))
		case m[6] >= 0:
			out = append(out, h.Link(h.Href(address(part(4))), inline(part(3))))
		default:
			out = append(out, h.Link(h.Href(part(5)), part(5)))
		}
	}
	return h.Group(append(out, h.Group(s[at:])))
}

// address changes "tables.md#x" to "/tables#x".
func address(s string) string {
	name, anchor, _ := strings.Cut(s, "#")
	if strings.HasSuffix(name, ".md") && !strings.Contains(name, "/") {
		name = "/" + strings.TrimSuffix(name, ".md")
	}
	if anchor != "" {
		name += "#" + anchor
	}
	return name
}

var (
	goToken   = regexp.MustCompile(`(//[^\n]*)|("(?:\\.|[^"\\\n])*"|` + "`[^`]*`" + `)|\b(package|import|type|struct|func|return|if|else|for|range|defer|go|var|const|switch|case|default|nil|true|false|bool|string|int|int64|float64|error|any)\b`)
	jsToken   = regexp.MustCompile(`(//[^\n]*)|("(?:\\.|[^"\\\n])*"|` + "`[^`]*`" + `)|\b(const|let|await|return|try|catch|new|true|false|null)\b`)
	htmlToken = regexp.MustCompile(`(<!--.*?-->)|("[^"{}]*")|(\{\{.*?\}\})`)
	shToken   = regexp.MustCompile(`(?m)(^#[^\n]*|\s{2,}#[^\n]*)|("[^"\n]*"|'[^'\n]*')|^(go|git|cd|cp|curl|docker|mkdir)\b`)
)

func highlight(lang, code string) h.Node {
	re := map[string]*regexp.Regexp{"go": goToken, "js": jsToken, "json": jsToken, "sh": shToken, "html": htmlToken}[lang]
	if re == nil {
		return h.Group(code)
	}
	var out []h.Node
	at := 0
	for _, m := range re.FindAllStringSubmatchIndex(code, -1) {
		class := "k"
		if m[2] >= 0 {
			class = "c"
		} else if m[4] >= 0 {
			class = "s"
		}
		out = append(out, h.Group(code[at:m[0]]), h.Span(h.Class(class), code[m[0]:m[1]]))
		at = m[1]
	}
	return h.Group(append(out, h.Group(code[at:])))
}
