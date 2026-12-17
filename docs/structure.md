# Project Structure

- [Introduction](#introduction)
- [A Small App](#a-small-app)
- [A Larger App](#a-larger-app)
- [The Shape of a Subject File](#the-shape-of-a-subject-file)
- [Dependencies Between Subjects](#dependencies-between-subjects)
- [Reading the App](#reading-the-app)
- [The Data Folder](#the-data-folder)
- [Static Files](#static-files)

## Introduction

Bothy does not demand a folder structure. Start with one `main.go`. When the app has more than one subject, use one file for each subject, with [the shape](#the-shape-of-a-subject-file) on this page.

## A Small App

```txt
myapp/
    main.go
    main_test.go
    data/           made on the first start
```

Keep `data` out of Git. It contains the database and the key for sessions.

## A Larger App

When the app has more than one subject, give each subject its own file. A subject is one kind of data and what you do with it, such as trips or kit.

```txt
myapp/
    main.go       New, services, one call for each subject, the menu, Run
    trips.go      One subject
    kit.go        One subject
    overview.go   A page that uses more than one subject
    views/        Templates, if you use them
    static/
```

`main.go` is then the map of the app. A reader sees each subject, the order of the dependencies and the menu:

```go
app := bothy.New("Trips")
bothy.AddAccounts(app)

trips := bothy.Manage[Trip](app, "/trips", "Trips", "trips", bothy.SignedIn)
kit := addKit(app, trips)
home := addOverview(app, trips, kit)

app.Menu(home, trips.List, kit.List)
app.Run()
```

See `examples/trips`. A subject that needs no code of its own, such as trips there, is one line with [`Manage`](manage.md).

## The Shape of a Subject File

Each subject file has five parts, in this order:

1. **Data.** The struct of the table, and the structs of the inputs and of the page parameters.
2. **Handles.** One struct with a field for each table, action and page that other files use, and a field for each service that the code of the subject uses.
3. **Contents.** One function, such as `addTrips`, that declares everything. Each declaration is one line: a name, a path, a policy and a method. There is no other code here.
4. **Actions.** One method for each action, in the order of the contents.
5. **Pages.** One method for each page, in the order of the contents.

```go
package main

import (
	"fmt"

	"bothy"
	"bothy/h"
	"bothy/ui"
)

// 1. Data

type Trip struct {
	Name   string `max:"80"`
	Leaves string `label:"Leaves on" kind:"date"`
}

type TripRef struct {
	ID string `max:"40"`
}

// 2. Handles

type Trips struct {
	Rows   *bothy.Table[Trip]
	Add    *bothy.Act[Trip, bothy.Row[Trip]]
	Remove *bothy.Act[TripRef, bothy.Row[Trip]]
	List   *bothy.Route
	Show   *bothy.RouteFor[TripRef]
}

// 3. Contents

func addTrips(app *bothy.App) *Trips {
	t := &Trips{Rows: bothy.OpenTable[Trip](app, "trips")}
	t.Add = bothy.Action(app, "add_trip", "Add a trip.", bothy.SignedIn, t.add)
	t.Remove = bothy.Action(app, "remove_trip", "Remove a trip.", bothy.SignedIn, t.remove, bothy.AskHuman(t.explainRemove))
	t.List = app.Page("/trips", "Trips", bothy.SignedIn, t.list)
	t.Show = bothy.PageFor(app, "/trips/{id}", "Trip", bothy.SignedIn, t.show)
	return t
}

// 4. Actions

func (t *Trips) add(c *bothy.Ctx, in Trip) (bothy.Row[Trip], error) {
	row, err := t.Rows.Add(c, in)
	if err == nil {
		c.GoTo(t.Show.Href(TripRef{ID: row.ID}))
	}
	return row, err
}

func (t *Trips) remove(c *bothy.Ctx, in TripRef) (bothy.Row[Trip], error) {
	c.GoTo(t.List.Href())
	return t.Rows.Remove(c, in.ID)
}

func (t *Trips) explainRemove(c *bothy.Ctx, in TripRef) string {
	trip, ok := t.Rows.Get(c, in.ID)
	if !ok {
		return "Remove a trip that does not exist now."
	}
	return fmt.Sprintf("Remove the trip %s.", trip.Data.Name)
}

// 5. Pages

func (t *Trips) list(c *bothy.Ctx) (h.Node, error) {
	return h.Group(
		ui.Head("Trips", c.DialogForm("Add a trip", t.Add)),
		h.Ul(h.Class("list"), h.Each(t.Rows.Where(c, "1 order by leaves"), func(r bothy.Row[Trip]) h.Node {
			return h.Li(h.Key(r.ID), t.Show.Link(c, TripRef{ID: r.ID}, r.Data.Name))
		})),
	), nil
}

func (t *Trips) show(c *bothy.Ctx, p TripRef) (h.Node, error) {
	trip, ok := t.Rows.Get(c, p.ID)
	if !ok {
		return nil, bothy.Fail(404, "This trip does not exist.")
	}
	c.Title(trip.Data.Name)
	return h.Group(
		ui.Head(trip.Data.Name, c.DialogForm("Remove", t.Remove, bothy.Fix("id", trip.ID), bothy.FormClass("danger"))),
		ui.Facts(ui.Pair{Name: "Leaves", Value: trip.Data.Leaves}),
	), nil
}

func main() {
	app := bothy.New("Trips")
	bothy.AddAccounts(app)
	trips := addTrips(app)
	app.Menu(trips.List)
	app.Run()
}
```

The contents are the important part. They read as a list of routes, so a reviewer can examine all the policies of a subject in a few lines.

A method can use `t.Show` and `t.Add`, even if the contents assign them after the method's own line. The methods run only when a request arrives, and by then the contents have assigned each field.

> [!WARNING]
> Go does not tell you about a field of the handles that you forget to assign. It is `nil`, and the first page that uses it stops with a message that has the line. A test that opens each page finds it.

For a small app, closures in `main` are clearer than this shape. Use the shape when the app has more than one subject.

## Dependencies Between Subjects

- A subject gets the handles of another subject as an argument: `addKit(app, trips)`. This is the rule of [Sharing Services](services.md), applied to handles.
- A dependency goes in one direction. If a page needs trips and kit, and kit needs trips, the page goes in a third file, such as `overview.go`. Go then shows the order in `main`, and refuses a variable that is used before it is made.
- A field that other files use starts with a capital letter. A field only for the code of the subject does not.

There is no global state and no service container. See [Sharing Services](services.md).

## Reading the App

`app describe` lists the declarations of each file under `files`, with the line and the policy. For a subject file, the list has the same order as its contents:

```json
"examples/trips/kit.go": [
  "41: table kit",
  "42: action add_kit: signed-in",
  "43: action pack_kit: signed-in",
  "44: action remove_kit: signed-in",
  "45: page /kit: signed-in",
  "46: page /trips/{id}/kit: signed-in"
]
```

Compare the two before each release. See [Reviewing Policies](authorization.md#reviewing-policies).

## The Data Folder

| File | Content |
|---|---|
| `app.db` | The SQLite database |
| `app.db-wal`, `app.db-shm` | Work files of SQLite, while the app runs |
| `secret` | The key for sessions |
| `lock` | Stops a second app that uses the same folder |

## Static Files

Put the files in the program with `embed`, so that the deployment stays one file:

```go
package main

import (
	"os"

	"bothy"
)

func main() {
	app := bothy.New("Trips")
	// With embed, use an embed.FS here in place of os.DirFS.
	app.Files("/static/", os.DirFS("static"))
	app.Run()
}
```

Bothy does not show a list of the files in a folder. Everyone can open a static file, so do not put private files there.
