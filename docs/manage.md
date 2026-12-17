# Managed Sections

- [Introduction](#introduction)
- [Making a Section](#making-a-section)
- [Linking Sections](#linking-sections)
- [Using the Result](#using-the-result)
- [Limits](#limits)

## Introduction

Many parts of an app are the same: a list, a search, an edit page and a form. `bothy.Manage` makes all of them from one struct.

## Making a Section

```go
package main

import "bothy"

type Trip struct {
	Name   string `max:"80" unique:"nocase"`
	Leaves string `label:"Leaves on" kind:"date"`
	Status string `options:"Idea|Booked|Complete"`
	Notes  string `kind:"long" optional:""`
}

func main() {
	app := bothy.New("Trips")
	bothy.AddAccounts(app)
	trips := bothy.Manage[Trip](app, "/trips", "Trips", "trips", bothy.SignedIn)
	app.Menu(trips.List)
	app.Run()
}
```

The arguments are the path, the title, the name of the table and the [policy](authorization.md).

You get:

- a page with search, sort and pages at `/trips`
- a page to edit each trip at `/trips/{id}`
- the actions `add_trip`, `change_trip`, `remove_trip` and `list_trips`

The singular name comes from the Go type. The actions are also [API calls and MCP tools](agents.md). An AI agent must [ask a person](agents.md#human-approval) before it removes a trip.

## Linking Sections

Use `ref` for the ID of a row in a different table:

```go
type Trip struct {
	Name string `max:"80"`
}

type Kit struct {
	Item   string `max:"80"`
	Trip   string `ref:"trips cascade"`
	Packed bool
}

func addSections() {
	bothy.Manage[Trip](app, "/trips", "Trips", "trips", bothy.SignedIn)
	bothy.Manage[Kit](app, "/kit", "Kit", "kit", bothy.SignedIn)
}
```

The form shows the trips as a list, and the table shows a link. With `cascade`, the removal of a trip also removes its kit.

If the policy of "Trips" does not permit the user, the kit page does not show the names of the trips.

The other table does not need to come from `Manage`. A table from `OpenTable` gives the list with [`Choices`](tables.md#choices-for-a-form).

## Using the Result

`Manage` returns a `*bothy.Managed[T]`. It has all the methods of the [table](tables.md), and the handles of the two pages:

| Field | Use |
|---|---|
| `Table` | The table, for a function that takes a `*bothy.Table[T]` |
| `List` | The page with the list, such as `/trips`. Give it to `app.Menu` |
| `Show` | The page for one item, such as `/trips/{id}`. Its parameter is `bothy.RowRef` |

```go
all := bothy.Manage[Trip](app, "/trips", "Trips", "trips", bothy.SignedIn)

app.Page("/", "Overview", bothy.SignedIn, func(c *bothy.Ctx) (h.Node, error) {
	next, ok := all.First(c, "status = ? order by leaves", "Booked")
	if !ok {
		return h.P("No booked trips. ", all.List.Link(c, "See all trips")), nil
	}
	return h.P("Next: ", all.Show.Link(c, bothy.RowRef{ID: next.ID}, next.Data.Name)), nil
})
```

## Limits

All users that the policy permits can see and change all rows. If each user has private rows, put [`owner`](authorization.md#owned-rows) on a field. The section then shows each user only their own rows.

The fields must have a type that a [form](validation.md#available-types) can show.
