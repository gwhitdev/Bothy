# Pages

- [Introduction](#introduction)
- [Parameters](#parameters)
- [The Page Title](#the-page-title)
- [The Menu](#the-menu)
- [Links Between Pages](#links-between-pages)
- [Errors](#errors)

## Introduction

A page has a path, a title, a policy and a function that returns HTML. `app.Page` returns a handle, `*bothy.Route`.

```go
about := app.Page("/about", "About", bothy.Public, func(c *bothy.Ctx) (h.Node, error) {
	return h.Group(h.H1("About"), h.P("We plan trips.")), nil
})
```

The [policy](authorization.md) is necessary. The app does not start without one.

Use the handle for [the menu](#the-menu) and for [links](#links-between-pages). If you write the name of a handle incorrectly, the program does not compile.

## Parameters

A path with a name in braces needs `bothy.PageFor`. Put the parameters in a struct. Each name in braces must be a field of the struct:

```go
type TripRef struct {
	ID string `max:"40"`
}

func addTripPage() *bothy.RouteFor[TripRef] {
	return bothy.PageFor(app, "/trips/{id}", "Trip", bothy.SignedIn, func(c *bothy.Ctx, p TripRef) (h.Node, error) {
		trip, ok := trips.Get(c, p.ID)
		if !ok {
			return nil, bothy.Fail(404, "This trip does not exist.")
		}
		c.Title(trip.Data.Name)
		return h.H1(trip.Data.Name), nil
	})
}
```

The fields have the same [tags and checks](validation.md) as the input of an action. The rules:

- If a name in braces has no field, the app does not start. The message names the line.
- `app.Page` with braces in the path does not start. Use `PageFor`.
- A field that is not in the path comes from the part after `?`, and it is optional. `/trips/x?page=2` sets the field `Page`.
- If a value in the path is not correct, the user gets a 404. If a value after `?` is not correct, the user gets a 400 with the message of the check.
- `{path...}` takes the rest of the path, with its slashes.

Bothy uses the patterns of Go's `http.ServeMux`. If two paths match, the more specific one wins. `c.Param("id")` and `c.Query("status")` still read the request, but the struct is clearer.

## The Page Title

The title is in the browser tab and in the menu. `c.Title` changes it for one request.

## The Menu

Give the handles to `app.Menu`, in order. Each link uses the title of its page. A user sees only the pages that the policies permit.

```go
app.Menu(home, about)
```

For a section from [`Manage`](manage.md#using-the-result), use its `List`: `app.Menu(home, trips.List)`.

A page with parameters cannot be in the menu, because a menu link has no values for them. The compiler refuses it.

`app.Nav` adds your own content on the right of the header.

## Links Between Pages

Make a link from the handle. `Link` shows nothing if the user cannot open the page, the same as `c.Form`:

```go
tripPage.Link(c, TripRef{ID: id}, "Open the trip")
about.Link(c, "About us")
```

`Href` gives the address as text. It escapes each value. A field that is not in the path goes after `?` if it is not empty:

```go
href := tripPage.Href(TripRef{ID: id})
c.GoTo(href)
```

If a value in the path is empty, the page stops with a message, because the address would go to a different page.

A link is a normal `<a>`. The browser gets the next page and changes only the differences. If JavaScript is off, the link works as usual. To load the full page again, add `h.On("data-full", true)` to the link.

## Errors

Return `bothy.Fail` to show an error page with your message. Bothy keeps all other errors private. See [Errors and Logging](errors.md).
