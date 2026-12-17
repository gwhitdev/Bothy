package bothy

import (
	"strings"
	"testing"

	"bothy/h"
)

type hut struct {
	Name string `max:"40"`
}

type visit struct {
	Who string `max:"40"`
	Hut string `ref:"huts"`
}

func TestChoicesFromOpenTable(t *testing.T) {
	a := newApp(t, t.TempDir())
	w := &world{t: t, app: a}
	a.Users = func(id string) (User, bool) { return User{ID: id}, true }
	anyone := Allow("anyone", func(*Ctx) bool { return true })
	huts := OpenTable[hut](a, "huts")
	show := PageFor(a, "/huts/{id}", "Hut", Public, func(c *Ctx, p RowRef) (h.Node, error) { return h.P("hut"), nil })
	huts.Choices(anyone, show)
	visits := Manage[visit](a, "/visits", "Visits", "visits", anyone)
	plan := Action(a, "plan", "Plan a visit.", Public, func(c *Ctx, in visit) (int, error) { return 0, nil })
	a.Page("/plan", "Plan", Public, func(c *Ctx) (h.Node, error) { return c.Form(plan), nil })
	w.serve()

	corrour, _ := huts.Add(nil, hut{Name: "Corrour"})
	huts.Add(nil, hut{Name: "Hutchison"})
	visits.Add(nil, visit{Who: "Isla", Hut: corrour.ID})

	c, b := w.get(w.web, "/plan")
	want(t, "a form gets a list", c, b, 200, "<select", `value="`+corrour.ID+`"`, ">Corrour<", ">Hutchison<")
	c, b = w.get(w.web, "/visits")
	want(t, "the grid of Manage gets a label with a link", c, b, 200, `href="/huts/`+corrour.ID+`"`, ">Corrour<")
}

func TestChoicesWithoutAPage(t *testing.T) {
	a := newApp(t, t.TempDir())
	w := &world{t: t, app: a}
	a.Users = func(id string) (User, bool) { return User{ID: id}, true }
	anyone := Allow("anyone", func(*Ctx) bool { return true })
	huts := OpenTable[hut](a, "huts")
	huts.Choices(anyone, nil)
	visits := Manage[visit](a, "/visits", "Visits", "visits", anyone)
	w.serve()
	corrour, _ := huts.Add(nil, hut{Name: "Corrour"})
	visits.Add(nil, visit{Who: "Isla", Hut: corrour.ID})
	c, b := w.get(w.web, "/visits")
	want(t, "a label without a link", c, b, 200, ">Corrour<")
	if strings.Contains(b, `href="/huts/`) {
		t.Error("a link to a page that does not exist: " + b)
	}
}

func TestChoicesMistakes(t *testing.T) {
	nop := func(*Ctx, visit) (int, error) { return 0, nil }

	a := newApp(t, t.TempDir())
	OpenTable[hut](a, "huts")
	line := nextLine()
	Action(a, "plan", "Plan a visit.", Public, nop)
	stops(t, "a form without choices", "bothy: "+line+": plan.hut has ref to the table huts, but that table gives no choices for a form", func() { a.Handler() })
	a.Close()

	a = newApp(t, t.TempDir())
	OpenTable[hut](a, "huts")
	Action(a, "plan", "Plan a visit.", Public, nop, MachinesOnly()) // A program can send an ID.
	a.Handler()
	a.Close()

	a = newApp(t, t.TempDir())
	defer a.Close()
	a.Users = func(id string) (User, bool) { return User{ID: id}, true }
	huts := OpenTable[hut](a, "huts")
	stops(t, "no policy", "has no policy", func() { huts.Choices(Policy{}, nil) })
	huts.Choices(SignedIn, nil)
	stops(t, "two times", "table huts has choices already", func() { huts.Choices(SignedIn, nil) })
	managed := Manage[hut](a, "/places", "Places", "places", SignedIn)
	stops(t, "a table of Manage", "table places has choices already", func() { managed.Choices(SignedIn, nil) })
	late := OpenTable[hut](a, "late")
	a.Handler()
	stops(t, "after the start", "call Choices before the app starts", func() { late.Choices(SignedIn, nil) })
}
