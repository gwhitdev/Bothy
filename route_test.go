package bothy

import (
	"net/http/httptest"
	"strings"
	"testing"

	"bothy/h"
)

type tripRef struct {
	ID   string `max:"10"`
	Page int    `min:"1" max:"99"`
	Tab  string `options:"kit|people"`
}

type fileRef struct {
	Path string `max:"200"`
}

func TestPageFor(t *testing.T) {
	a := newApp(t, t.TempDir())
	w := &world{t: t, app: a}
	var trip *RouteFor[tripRef]
	var secret *Route
	home := a.Page("/", "Home", Public, func(c *Ctx) (h.Node, error) {
		return h.Group(trip.Link(c, tripRef{ID: "a b", Page: 2}, "Open"), secret.Link(c, "Secret")), nil
	})
	trip = PageFor(a, "/trips/{id}", "Trip", Public, func(c *Ctx, p tripRef) (h.Node, error) {
		return h.P("trip=", p.ID, " page=", p.Page, " tab=", p.Tab), nil
	})
	file := PageFor(a, "/files/{path...}", "File", Public, func(c *Ctx, p fileRef) (h.Node, error) {
		return h.P("file=", p.Path), nil
	})
	secret = a.Page("/secret", "Secret", Role("admin"), func(c *Ctx) (h.Node, error) { return h.P("x"), nil })
	a.Menu(home, secret)
	w.serve()

	for _, c := range []struct{ got, want string }{
		{trip.Href(tripRef{ID: "a b/c"}), "/trips/a%20b%2Fc"},
		{trip.Href(tripRef{ID: "x", Page: 3, Tab: "kit"}), "/trips/x?page=3&tab=kit"},
		{file.Href(fileRef{Path: "a b/c.txt"}), "/files/a%20b/c.txt"},
		{home.Href(), "/"},
		{trip.Path(), "/trips/{id}"},
	} {
		if c.got != c.want {
			t.Errorf("Href: %q, want %q", c.got, c.want)
		}
	}
	stops(t, "empty value in the path", "needs a value for id", func() { trip.Href(tripRef{}) })

	c, b := w.get(w.web, "/")
	want(t, "link", c, b, 200, `href="/trips/a%20b?page=2"`, ">Home<")
	if strings.Contains(b, "/secret") {
		t.Error("a link or a menu item shows a page that the user cannot open: " + b)
	}
	c, b = w.get(w.web, "/trips/x?page=3&tab=kit")
	want(t, "values", c, b, 200, "trip=x page=3 tab=kit")
	c, b = w.get(w.web, "/trips/x")
	want(t, "no query", c, b, 200, "trip=x page=0 tab=")
	c, b = w.get(w.web, "/trips/0123456789x")
	want(t, "a path value that is too long", c, b, 404)
	c, b = w.get(w.web, "/trips/x?page=many")
	want(t, "a query value that is not a number", c, b, 400, "The value of page in the address is not correct.")
	c, b = w.get(w.web, "/trips/x?tab=other")
	want(t, "a query value that is not an option", c, b, 400, "The value of tab")
	c, b = w.get(w.web, "/files/a%20b/c.txt")
	want(t, "rest of the path", c, b, 200, "file=a b/c.txt")
}

func TestRouteMistakes(t *testing.T) {
	a := newApp(t, t.TempDir())
	defer a.Close()
	other := newApp(t, t.TempDir())
	defer other.Close()
	view := func(c *Ctx) (h.Node, error) { return nil, nil }
	ref := func(c *Ctx, p tripRef) (h.Node, error) { return nil, nil }

	line := nextLine()
	f := func() { a.Page("/t/{id}", "T", Public, view) }
	stops(t, "braces in Page", "bothy: "+line+": page /t/{id} has {id}. Use bothy.PageFor", f)

	line = nextLine()
	f = func() { PageFor(a, "/u/{key}", "U", Public, ref) }
	stops(t, "no field", "bothy: "+line+": page /u/{key} has {key}, but tripRef has no field key", f)

	stops(t, "no policy", "has no policy", func() { PageFor(a, "/v/{id}", "V", Policy{}, ref) })
	stops(t, "reserved", "is reserved", func() { PageFor(a, "/api/{id}", "V", Public, ref) })
	stops(t, "computed", "cannot be computed", func() {
		PageFor(a, "/w/{id}", "W", Public, func(c *Ctx, p struct {
			ID  string `max:"9"`
			Sum string `computed:""`
		}) (h.Node, error) {
			return nil, nil
		})
	})

	var unset *Route
	stops(t, "nil in the menu", "the menu has a nil page", func() { a.Menu(unset) })
	foreign := other.Page("/x", "X", Public, view)
	stops(t, "other app", "the page /x in the menu is from a different App", func() { a.Menu(foreign) })
	c := a.newCtx(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	stops(t, "nil link", "the handle of this page is nil", func() { unset.Link(c, "x") })
	var unsetFor *RouteFor[tripRef]
	stops(t, "nil link for", "the handle of this page is nil", func() { unsetFor.Href(tripRef{ID: "x"}) })
}

func TestManageReturnsHandles(t *testing.T) {
	a := newApp(t, t.TempDir())
	w := &world{t: t, app: a}
	type Hut struct {
		Name string `max:"40"`
	}
	a.Users = func(id string) (User, bool) { return User{ID: id}, true }
	anyone := Allow("anyone", func(*Ctx) bool { return true }) // Manage refuses Public.
	huts := Manage[Hut](a, "/huts", "Huts", "huts", anyone)
	a.Menu(huts.List)
	w.serve()
	r, err := huts.Add(nil, Hut{Name: "Corrour"})
	if err != nil {
		t.Fatal(err)
	}
	if huts.List.Href() != "/huts" || huts.Show.Href(RowRef{ID: r.ID}) != "/huts/"+r.ID {
		t.Errorf("wrong addresses: %s %s", huts.List.Href(), huts.Show.Href(RowRef{ID: r.ID}))
	}
	c, b := w.get(w.web, "/huts")
	want(t, "list", c, b, 200, `href="/huts/`+r.ID+`"`, ">Huts<")
	c, b = w.get(w.web, huts.Show.Href(RowRef{ID: r.ID}))
	want(t, "one item", c, b, 200, "Corrour")
}
