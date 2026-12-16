# Pages

- [Introduction](#introduction)
- [Parameters](#parameters)
- [The Page Title](#the-page-title)
- [The Menu](#the-menu)
- [Links Between Pages](#links-between-pages)
- [Errors](#errors)

## Introduction

A page has a path, a title, a policy and a function that returns HTML.

```go
app.Page("/about", "About", bothy.Public, func(c *bothy.Ctx) (h.Node, error) {
	return h.Group(h.H1("About"), h.P("We plan trips.")), nil
})
```

The [policy](authorization.md) is necessary. The app does not start without one.

## Parameters

Put a name between braces for a part of the path that changes. Read it with `c.Param`:

```go
app.Page("/trips/{id}", "Trip", bothy.SignedIn, func(c *bothy.Ctx) (h.Node, error) {
	trip, ok := trips.Get(c, c.Param("id"))
	if !ok {
		return nil, bothy.Fail(404, "This trip does not exist.")
	}
	c.Title(trip.Data.Name)
	return h.H1(trip.Data.Name), nil
})
```

Bothy uses the patterns of Go's `http.ServeMux`. If two paths match, the more specific one wins. `c.Query("status")` reads a value after the `?`.

## The Page Title

The title is in the browser tab and in the menu. `c.Title` changes it for one request.

## The Menu

Give the paths to `app.Menu`. Each link uses the title of its page. A user sees only the pages that the policies permit.

```go
app.Menu = []string{"/", "/trips", "/kit"}
```

`app.Nav` adds your own content on the right of the header.

## Links Between Pages

Use a normal link. The browser gets the next page and changes only the differences. If JavaScript is off, the link works as usual.

```go
h.Link(h.Href("/trips/"+id), "Open the trip")
```

To load the full page again, add `h.On("data-full", true)` to the link.

## Errors

Return `bothy.Fail` to show an error page with your message. Bothy keeps all other errors private. See [Errors and Logging](errors.md).
