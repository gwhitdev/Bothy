package bothy

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"bothy/h"
	"bothy/ui"
)

// This file has HTML templates. They use html/template from Go, which escapes
// each value for its position: text, attribute or address.

type views struct {
	files fs.FS
	pages map[string]*view
	names map[string]bool
}

// view is one file. The template functions need the request, so each copy of
// the template serves one request at a time. The pool keeps the copies.
type view struct {
	base *template.Template
	pool sync.Pool
}

type viewCopy struct {
	t *template.Template
	c *Ctx
}

// Templates reads all .html files below a folder:
//
//	//go:embed views
//	var files embed.FS
//
//	app.Templates(files, "views")
//
// With embed, the app stays one file. With os.DirFS("."), it reads the disk.
//
// The files in the folder "parts" are for all other files:
// {{template "parts/card.html" .}}. With BOTHY_DEV=1 the app reads the files
// again for each page.
func (a *App) Templates(files fs.FS, folder string) {
	files, err := fs.Sub(files, folder)
	if err != nil {
		mistake("bothy: " + err.Error())
	}
	v, err := a.readViews(files)
	if err != nil {
		mistake("bothy: " + err.Error())
	}
	a.views = v
}

var (
	blocked  = regexp.MustCompile(`(?i)<[a-z][^>]*\s(on[a-z]+|style)\s*=|<style|<script(\s[^>]*)?>`)
	external = regexp.MustCompile(`(?i)^<script\s[^>]*\bsrc\s*=`)
)

func (a *App) readViews(files fs.FS) (*views, error) {
	v := &views{files: files, pages: map[string]*view{}, names: map[string]bool{}}
	source := map[string]string{}
	err := fs.WalkDir(files, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".html") {
			return err
		}
		b, err := fs.ReadFile(files, path)
		if err != nil {
			return err
		}
		for _, m := range blocked.FindAllString(string(b), -1) {
			if !external.MatchString(m) {
				return fmt.Errorf("template %s has %q. The browser blocks inline scripts and styles. Use App.Script and App.Style", path, m)
			}
		}
		source[path] = string(b)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(source) == 0 {
		return nil, errors.New("there are no .html files in the folder of Templates")
	}
	shared := template.New("").Option("missingkey=error").Funcs(a.viewFuncs(&viewCopy{}))
	for _, name := range sortedKeys(source) {
		if strings.HasPrefix(name, "parts/") {
			if _, err := shared.New(name).Parse(source[name]); err != nil {
				return nil, err
			}
		}
	}
	for _, name := range sortedKeys(source) {
		t, err := shared.Clone()
		if err != nil {
			return nil, err
		}
		if !strings.HasPrefix(name, "parts/") {
			if _, err := t.New(name).Parse(source[name]); err != nil {
				return nil, err
			}
		}
		v.pages[name] = &view{base: t}
	}
	return v, nil
}

// View shows a template. Its result is the result of a page function:
//
//	return c.View("trips.html", trips.All(c))
func (c *Ctx) View(name string, data any) (h.Node, error) {
	v := c.app.views
	if v == nil {
		return nil, errors.New("call App.Templates before View")
	}
	if os.Getenv("BOTHY_DEV") == "1" {
		var err error
		if v, err = c.app.readViews(v.files); err != nil {
			return nil, err
		}
	}
	p := v.pages[name]
	if p == nil {
		return nil, fmt.Errorf("there is no template %s", name)
	}
	x, _ := p.pool.Get().(*viewCopy)
	if x == nil {
		t, err := p.base.Clone()
		if err != nil {
			return nil, err
		}
		x = &viewCopy{}
		x.t = t.Funcs(c.app.viewFuncs(x))
	}
	x.c = c
	var b bytes.Buffer
	err := x.t.ExecuteTemplate(&b, name, data)
	x.c = nil
	p.pool.Put(x)
	if err != nil {
		return nil, err
	}
	return h.Unsafe(b.String()), nil
}

// View adds a page that is only a template. The template gets the Ctx as its
// data, such as {{.User.Name}}.
func (a *App) View(path, title string, who Policy, name string) {
	if a.views == nil || a.views.pages[name] == nil {
		mistake("bothy: there is no template " + name + ". Call App.Templates first")
	}
	a.Page(path, title, who, func(c *Ctx) (h.Node, error) { return c.View(name, c) })
}

func nodeHTML(n h.Node) template.HTML {
	if n == nil {
		return ""
	}
	var b bytes.Buffer
	n.Render(&b)
	return template.HTML(b.String())
}

// viewFuncs are the functions that a template can use.
func (a *App) viewFuncs(x *viewCopy) template.FuncMap {
	part := func(name, file string, data any) func() h.Node {
		return func() h.Node {
			n, err := x.c.View(file, data)
			stopIf(err)
			return n
		}
	}
	m := template.FuncMap{
		"form": func(name string, opts ...FormOption) template.HTML { return nodeHTML(x.c.Form(name, opts...)) },
		"dialog": func(label, name string, opts ...FormOption) template.HTML {
			return nodeHTML(x.c.DialogForm(label, name, opts...))
		},
		"fix":    func(field string, v any) FormOption { return Fix(field, fmt.Sprint(v)) },
		"fill":   func(field string, v any) FormOption { return Fill(field, fmt.Sprint(v)) },
		"button": Button,
		"say":    Say,
		"class":  FormClass,
		"part": func(name, file string, data any) template.HTML {
			c := x.c
			return nodeHTML(c.Part(name, part(name, file, data)))
		},
		"later": func(name, file string, data any) template.HTML {
			return nodeHTML(x.c.Later(name, part(name, file, data)))
		},
		"node":  nodeHTML,
		"user":  func() User { return x.c.User },
		"param": func(n string) string { return x.c.Param(n) },
		"query": func(n string) string { return x.c.Query(n) },
		"time":  func(t time.Time) template.HTML { return nodeHTML(ui.Time(t)) },
		"ago":   Ago,
		"badge": func(tone, text string) (template.HTML, error) {
			switch t := ui.Tone(tone); t {
			case ui.Neutral, ui.Info, ui.Good, ui.Warn, ui.Bad:
				return nodeHTML(ui.Badge(t, text)), nil
			}
			return "", fmt.Errorf("badge does not know the tone %s", tone)
		},
	}
	for n, f := range a.Funcs {
		if m[n] != nil {
			mistake("bothy: the template function " + n + " is part of Bothy")
		}
		m[n] = f
	}
	return m
}
