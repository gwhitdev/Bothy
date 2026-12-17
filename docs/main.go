// The documentation of Bothy, as a website. It is also a Bothy app:
//
//	go run ./docs            start the website
//	go run ./docs contents   update the list of contents in each page
package main

import (
	"embed"
	"os"
	"regexp"
	"strings"

	"bothy"
	"bothy/h"
	"bothy/ui"
)

//go:embed *.md
var files embed.FS

type group struct {
	Title string
	Pages []string
}

var (
	pages = map[string]page{}
	menu  []group // From documentation.md.
	order []string
)

func load() {
	b, _ := files.ReadFile("documentation.md")
	link := regexp.MustCompile(`\]\((\w[\w-]*)\.md\)`)
	for _, l := range strings.Split(string(b), "\n") {
		if t, ok := strings.CutPrefix(l, "- ## "); ok {
			menu = append(menu, group{Title: t})
		} else if m := link.FindStringSubmatch(l); m != nil {
			md, err := files.ReadFile(m[1] + ".md")
			if err != nil {
				panic(err)
			}
			pages[m[1]] = parse(m[1], string(md))
			order = append(order, m[1])
			g := &menu[len(menu)-1]
			g.Pages = append(g.Pages, m[1])
		}
	}
}

func main() {
	load()
	if len(os.Args) > 1 && os.Args[1] == "contents" {
		for _, n := range order {
			name := "docs/" + n + ".md"
			md, err := os.ReadFile(name)
			if err != nil {
				panic(err)
			}
			if err := os.WriteFile(name, []byte(withContents(string(md))), 0o644); err != nil {
				panic(err)
			}
		}
		return
	}
	app := bothy.New("Bothy")
	setup(app)
	app.Run()
}

// withContents puts the list of contents below the title.
func withContents(md string) string {
	title, _, _ := strings.Cut(md, "\n")
	_, rest, _ := strings.Cut(md, "\n## ")
	return title + "\n\n" + parse("", md).contents() + "\n## " + rest
}

type hit struct{ Page, Title, Section, Slug, Text string }

func setup(app *bothy.App) {
	app.Migrate("search", `create virtual table sections using fts5(title, section, text, page unindexed, slug unindexed, tokenize = 'porter')`)
	app.Start = func() { index(app) }
	app.Style = style
	app.Script = script
	app.Nav = func(c *bothy.Ctx) h.Node {
		return h.Group(h.El("form", h.Class("find"), h.A("action", "/search"),
			h.El("input", h.A("type", "search"), h.A("name", "q"), h.A("aria-label", "Search the documentation"), h.A("placeholder", "Search"))),
			h.Link(h.Href("https://github.com/gwhitdev/Bothy"), "GitHub"))
	}
	app.Page("/", "Documentation", bothy.Public, func(c *bothy.Ctx) (h.Node, error) {
		return h.Div(h.H1("Documentation"), h.P("Bothy is a web framework in Go for people and programs."),
			h.P(ui.LinkButton("/installation", "Start with the installation")), contentsList("", true)), nil
	})
	type pageRef struct {
		Page string `max:"80"`
	}
	bothy.PageFor(app, "/{page}", "Documentation", bothy.Public, func(c *bothy.Ctx, ref pageRef) (h.Node, error) {
		p, ok := pages[ref.Page]
		if !ok {
			return nil, bothy.Fail(404, "This page does not exist.")
		}
		c.Title(p.Title)
		return frame(p.Name, h.Group(p.html(), neighbors(p.Name))), nil
	})
	app.Page("/search", "Search", bothy.Public, func(c *bothy.Ctx) (h.Node, error) {
		q := c.Query("q")
		hits := find(c, q)
		var result h.Node
		if len(hits) > 0 {
			result = h.Ul(h.Class("hits"), h.Each(hits, func(x hit) h.Node {
				title := x.Title
				if x.Section != x.Title {
					title += ": " + x.Section
				}
				return h.Li(h.Key(x.Page+"-"+x.Slug), h.Link(h.Href("/"+x.Page+"#"+x.Slug), title), h.P(marked(x.Text)))
			}))
		} else if strings.TrimSpace(q) != "" {
			result = ui.Empty("No results", "Try one different word, such as “policy” or “table”.")
		}
		return frame("", h.Group(h.H1("Search"),
			h.El("form", h.Class("search"), h.A("action", "/search"), h.A("role", "search"), h.On("data-search", true),
				h.El("input", h.A("type", "search"), h.A("name", "q"), h.A("value", q), h.A("aria-label", "Search for"), h.A("autocomplete", "off")),
				h.El("button", h.A("type", "submit"), "Search")), h.Br(), result)), nil
	})
}

// frame puts the menu beside the page. On a phone, the menu is below it.
func frame(now string, body h.Node) h.Node {
	return h.Div(h.Class("docs"),
		h.Link(h.Class("to-menu"), h.Href("#menu"), "All pages"),
		h.Article(h.Key("article-"+now), body),
		h.Nav(h.ID("menu"), h.A("aria-label", "Documentation"), contentsList(now, false)))
}

func contentsList(now string, columns bool) h.Node {
	class := "groups"
	if columns {
		class = "groups columns"
	}
	return h.Div(h.Class(class), h.Each(menu, func(g group) h.Node {
		return h.Div(h.H2(g.Title), h.Ul(h.Each(g.Pages, func(n string) h.Node {
			title := pages[n].Title
			if g.Title == "Database" && n == "database" {
				title = "Getting Started"
			}
			return h.Li(ui.NavLink("/"+now, "/"+n, title))
		})))
	}))
}

func neighbors(now string) h.Node {
	var prev, next h.Node
	for i, n := range order {
		if n != now {
			continue
		}
		if i > 0 {
			prev = h.Link(h.Href("/"+order[i-1]), h.Small("Previous"), h.Br(), pages[order[i-1]].Title)
		}
		if i < len(order)-1 {
			next = h.Link(h.Class("next"), h.Href("/"+order[i+1]), h.Small("Next"), h.Br(), pages[order[i+1]].Title)
		}
	}
	return h.Nav(h.Class("neighbors"), h.A("aria-label", "Previous and next page"), prev, next)
}

// index puts each section of each page in the search table.
func index(app *bothy.App) {
	err := app.Do(func(c *bothy.Ctx) error {
		if _, err := c.Exec("delete from sections"); err != nil {
			return err
		}
		for _, n := range order {
			p := pages[n]
			for _, s := range p.Sections[1:] {
				if _, err := c.Exec("insert into sections(title, section, text, page, slug) values (?, ?, ?, ?, ?)", p.Title, s.Title, s.Text, n, s.Slug); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		panic(err)
	}
}

func find(c *bothy.Ctx, q string) []hit {
	var words []string
	for _, w := range strings.Fields(q) {
		words = append(words, `"`+strings.ReplaceAll(w, `"`, `""`)+`"*`)
	}
	if len(words) == 0 || len(words) > 10 {
		return nil
	}
	return bothy.Query[hit](c, `
		select page, title, section, slug, snippet(sections, 2, char(1), char(2), '…', 24) as text
		from sections where sections match ?
		order by bm25(sections, 8, 10, 1) limit 20`, strings.Join(words, " "))
}

// marked changes the signs from snippet to <mark>.
func marked(s string) h.Node {
	var out []h.Node
	for i, part := range strings.Split(s, "\x01") {
		if i == 0 {
			out = append(out, h.Group(part))
			continue
		}
		word, rest, _ := strings.Cut(part, "\x02")
		out = append(out, h.El("mark", word), h.Group(rest))
	}
	return h.Group(out)
}

const script = `document.addEventListener("click", async e => {
	const b = e.target.closest("[data-copy]");
	if (!b) return;
	await navigator.clipboard.writeText(b.parentElement.querySelector("code").textContent);
	bothy.toast("Copied");
});`

const style = `
:root{--wide:76rem}
.docs{display:grid;gap:2rem 4rem;grid-template-columns:minmax(0,1fr)}
.docs article{min-width:0;max-width:46rem}
.docs h2{margin:3rem 0 1rem;font-size:1.6rem}
.docs h3{margin:2rem 0 .6rem;font-size:1.2rem}
.docs h4{margin:1.5rem 0 .5rem}
.docs article :is(h2,h3,h4)>a{color:inherit;text-decoration:none}
.docs article :is(h2,h3,h4)>a:hover{text-decoration:underline}
.docs article>ul,.docs article>ol{padding-left:1.4rem;margin:0 0 1.25rem}
.docs article li{margin:.3rem 0}
.docs article>h1+ul{list-style:none;padding:0;margin-bottom:2rem}
.docs article>h1+ul ul{list-style:none;padding-left:1.25rem}
.docs :not(pre)>code{background:var(--wash);padding:.1em .35em;border-radius:.25rem;overflow-wrap:anywhere}
.docs .scroll{margin-bottom:1.25rem}
.docs td{vertical-align:top}
@media(max-width:40rem){.docs table{min-width:36rem}}
.docs td:first-child code{white-space:nowrap}
.sample{position:relative;margin-bottom:1.25rem}
.sample pre{margin:0;background:light-dark(#17211d,#0c1210);color:#e4ece8;padding:1.1rem 1.25rem;line-height:1.6;tab-size:4;border-radius:.6rem}
.sample button{position:absolute;top:.5rem;right:.5rem;min-height:2rem;padding:.1rem .7rem;font-size:.9rem;background:#24322d;color:#e4ece8;border-color:#7c9087;opacity:0}
.sample:hover button,.sample button:focus-visible{opacity:1}
@media(hover:none){.sample button{opacity:1}.sample pre{padding-top:2.9rem}}
@media(scripting:none){.sample button{display:none}}
.k{color:#95d3bf}.s{color:#f3c871}.c{color:#a3b4ac}
#menu .groups h2{font-size:1rem;margin:1.5rem 0 .4rem}
#menu .groups>:first-child h2{margin-top:0}
#menu ul,.columns ul{list-style:none;margin:0;padding:0}
#menu a{display:block;padding:.25rem 0 .25rem .9rem;color:var(--soft);text-decoration:none;border-left:4px solid var(--line)}
#menu a:hover{color:var(--ink)}
#menu a[aria-current]{color:var(--ink);font-weight:700;border-color:var(--lamp)}
.groups.columns{margin-top:2.5rem;gap:2rem}
.groups.columns h2{margin:0 0 .6rem;font-size:1.2rem}
.groups.columns li{margin:.35rem 0}
.neighbors{display:flex;justify-content:space-between;gap:1rem;margin-top:4rem;padding-top:1.25rem;border-top:1px solid var(--line)}
.neighbors a{text-decoration:none;font-weight:700}
.neighbors .next{text-align:right;margin-left:auto}
.docs article>.hits{list-style:none;margin:0;padding:0}
.docs .hits li{margin:0;padding:1rem 0;border-top:1px solid var(--line)}
.hits a{font-weight:700}.hits p{margin:.25rem 0 0}
mark{background:var(--lamp);color:#241a02;border-radius:.15rem;padding:0 .1em}
.find input{min-height:2.4rem;width:12rem}
@media(min-width:60rem){
 .docs{grid-template-columns:14rem minmax(0,1fr)}
 .to-menu{display:none}
 #menu{grid-column:1;grid-row:1;position:sticky;top:1.5rem;max-height:calc(100dvh - 3rem);overflow-y:auto;align-self:start;padding-bottom:1rem}
 .docs article{grid-column:2}
}`
