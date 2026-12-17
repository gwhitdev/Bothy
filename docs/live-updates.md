# Live Updates

- [Introduction](#introduction)
- [How It Works](#how-it-works)
- [Keys](#keys)
- [Parts](#parts)
- [Slow Parts](#slow-parts)
- [Limits](#limits)

## Introduction

A page that reads data stays up to date. When the data changes, each browser that shows the page gets the new version. You write no events, no cache keys and no JavaScript.

## How It Works

SQLite tells Bothy which tables each query reads. This also works through a join, a view or a subquery. Bothy puts the names in the page with a signature.

The browser opens one stream to the server. After a commit, Bothy finds the tables that changed and sends a signal. The browser then gets the page again, with the cookie of its own user. Thus a user never gets data that the policy hides.

The browser changes only the parts that are different. It keeps the focus, the scroll position and the text in a form.

## Keys

Put a key on each repeated element. The browser then knows which row moved and which row is new.

```go
h.Ul(h.Each(trips.All(c), func(t bothy.Row[Trip]) h.Node {
	return h.Li(h.Key(t.ID), t.Data.Name)
}))
```

## Parts

Usually, the browser gets the full page again. `c.Part` makes an area that updates alone:

```go
app.Page("/overview", "Overview", bothy.SignedIn, func(c *bothy.Ctx) (h.Node, error) {
	return h.Group(
		h.H1("Trips: ", trips.Count(c, "1")),
		c.Part("kit", func() h.Node { return h.P("Kit: ", kit.Count(c, "1")) }),
	), nil
})
```

If `kit` changes, the browser gets only this part. If `trips` changes, it gets the full page. Bothy finds the tables of each part, so you do not name them.

Give each part a different name. A part cannot be inside a different part.

The page function runs again for each part, but the other parts do not. Put the slow queries inside a part.

## Slow Parts

Use `c.Later` for a part that takes time. The page shows immediately, with an empty shape in its position. The part loads after that.

```go
app.Page("/report", "Report", bothy.SignedIn, func(c *bothy.Ctx) (h.Node, error) {
	return h.Group(
		h.H1("Report"),
		c.Later("weights", func() h.Node {
			total, _ := bothy.One[int](c, "select coalesce(sum(weight_g), 0) from kit")
			return h.P("Total weight: ", total, " g")
		}),
	), nil
})
```

## Limits

- A change in `kit` updates each page that reads `kit`, also if it shows different rows.
- Bothy sees only the changes that the app makes. If you change the database with a different program, the pages do not update.
- A hidden browser tab closes its stream. It gets the new page when the user returns.
- One client address can have 30 streams.
