# Proposal: A Clear Structure for Larger Apps

- [Summary](#summary)
- [The Problem](#the-problem)
- [The Design](#the-design)
    - [1. Declarations Return Handles](#1-declarations-return-handles)
    - [2. Pages with Typed Parameters](#2-pages-with-typed-parameters)
    - [3. A Typed Menu](#3-a-typed-menu)
    - [4. Template Names Checked at the Start](#4-template-names-checked-at-the-start)
    - [5. One Shape for Each Subject File](#5-one-shape-for-each-subject-file)
    - [6. The Source Line in Each Declaration](#6-the-source-line-in-each-declaration)
- [A Full Example](#a-full-example)
- [How the Principles Judge It](#how-the-principles-judge-it)
- [The Four Questions](#the-four-questions)
- [What This Does Not Solve](#what-this-does-not-solve)
- [What We Do Not Add](#what-we-do-not-add)
- [Plan](#plan)

## Summary

A developer must be able to read one file and know which data it keeps, which actions change the data, which pages show it, and who can do each thing. Each link between these parts must be a Go value, so that the compiler or the start of the app finds a wrong link.

This proposal makes four changes to the API and one rule for the layout of files:

1. `bothy.Action` and `app.Page` return a handle. Forms, links and the menu take the handle, not a string.
2. A page with parameters declares them in a struct. Bothy compares the struct with the path at the start.
3. `app.Menu` takes page handles.
4. Bothy checks the names of templates, actions and paths in templates at the start.
5. Each subject has one file with a fixed order: data, handles, a table of contents, then the bodies.

The strings stay where people and programs read them: the action name in the API and in MCP, and the path in the URL. Each string is written one time, in its declaration.

## The Problem

Bothy says "Fail at the Start" (principle 3). For a declaration, this is true. For a reference to a declaration, it is not. These references wait for a user:

| Reference | Today | What occurs after a spelling mistake |
|---|---|---|
| A form | `c.Form("add_entry")` | The page panics when a user opens it (`ctx.go:172`) |
| A field in a form | `bothy.Fix("id", v)` | The page panics when a user opens it (`ctx.go:147`) |
| A template | `c.View("timesheet.html", d)` | The page shows an error when a user opens it (`view.go:136`) |
| A menu item | `app.Menu = []string{"/trps"}` | The link is not there. Nobody is told (`app.go:303`) |
| A path parameter | `c.Param("idd")` | The value is `""`, so the page says "does not exist" |
| A link | `h.Href("/trip/" + id)` | The user gets a 404 |
| An action in a template | `{{form "add_entyr"}}` | The page panics when a user opens it |

There is a second problem. The docs say "give each subject its own file" (`docs/structure.md`), but they do not say what the file contains or in which order. In the examples, the policy, the path and the body of each page are mixed in one long call in `main`. In `examples/trips/main.go`, the overview page is 45 lines inside the call to `app.Page`. To find who can open a page, you read the start of the call. To find what it shows, you read to the end.

## The Design

### 1. Declarations Return Handles

`bothy.Action` returns a typed handle. `c.Form` and `c.DialogForm` take the handle.

```go
addEntry := bothy.Action(app, "add_entry", "Record hours for one day.", bothy.SignedIn, addEntryFunc)

c.Form(addEntry, bothy.Fill("day", today))
c.DialogForm("Add hours", addEntry)
```

```go
// The handle. In and Out are the types of the action.
type Act[In, Out any] struct{ /* unexported */ }

func (x *Act[In, Out]) Name() string

// c.Form and c.DialogForm accept any handle of an action.
type AnyAction interface{ def() *action } // Only Act satisfies it.
func (c *Ctx) Form(action AnyAction, opts ...FormOption) h.Node
```

A spelling mistake in `addEntry` does not compile.

Correction after step 2: a form for an action with `MachinesOnly()` still stops the page when it is first shown. An earlier version of this proposal said that `MachinesOnly()` could return a different type. Go cannot do this, because the value of an option cannot change the return type of `bothy.Action`. A separate function, such as `bothy.MachineAction`, could do it. We do not add it, because the mistake is rare and the message now names the line.

The name `"add_entry"` stays. The API, OpenAPI and MCP need it. It is written one time.

### 2. Pages with Typed Parameters

A page without parameters keeps its current shape, and returns a handle:

```go
trips := app.Page("/trips", "Trips", bothy.SignedIn, listTrips) // *bothy.Route
```

A page with parameters uses `bothy.PageFor`. The parameters are a struct. Its fields use the same tags as the input of an action:

```go
type TripRef struct {
	ID string `max:"40"`
}

show := bothy.PageFor(app, "/trips/{id}", "Trip", bothy.SignedIn,
	func(c *bothy.Ctx, p TripRef) (h.Node, error) { /* p.ID is the trip */ })
// show is *bothy.RouteFor[TripRef]
```

The rules:

- Each name in braces must match one field. Each field that is not in the path is read from the query string, and is optional. If one does not match, the app stops at the start: `bothy: page /trips/{id} has {id}, but TripRef has no field id`.
- A value from the path that fails the checks gives a 404. A value from the query that fails the checks gives a 400 with the message of the field.
- `app.Page` with braces in the path stops the app at the start, with a message that says to use `bothy.PageFor`.

Links come from the handle:

```go
func (r *Route) Href() string
func (r *RouteFor[P]) Href(p P) string

// Link returns nothing if the user cannot open the page, the same as Form.
func (r *Route) Link(c *Ctx, content ...any) h.Node
func (r *RouteFor[P]) Link(c *Ctx, p P, content ...any) h.Node
```

```go
show.Link(c, TripRef{ID: row.ID}, row.Data.Name)
c.GoTo(show.Href(TripRef{ID: row.ID}))
```

`Href` escapes each value. Today a developer must remember `url.PathEscape`.

Why two functions, and not one generic function? A page without parameters is most pages. With one function, each of them must write `func(c *bothy.Ctx, _ bothy.None)` and `trips.Href(bothy.None{})`. Two types also let the compiler refuse a page with parameters in the menu.

### 3. A Typed Menu

```go
app.Menu(home, trips.List, kit.List) // ...*bothy.Route
```

A `*RouteFor[P]` cannot go in the menu, because a menu link has no values for its parameters. The compiler refuses it. Today the field `Menu []string` accepts a path that does not exist, and shows nothing.

### 4. Template Names Checked at the Start

Templates stay `html/template`. Templates use strings, so Bothy checks the strings when the app starts:

```go
timesheet := app.Template("timesheet.html") // Stops the app if the file is not there.

return timesheet.Show(c, data)
```

When the app starts, after all declarations, Bothy reads the parse tree of each template, and finds each call with a constant string:

| In a template | Bothy checks at the start |
|---|---|
| `{{form "add_entry" ...}}`, `{{dialog "Text" "add_entry" ...}}` | The action exists, and a form can show it |
| `(fix "id" ...)`, `(fill "day" ...)` | The action has this field, and it is not computed |
| `{{template "parts/entry.html" .}}`, `{{part "rows" "parts/x.html" .}}` | The file exists |
| `{{href "/trips/{id}" .ID}}` (new) | A page has this pattern, and the number of values is correct |

`href` is a new function for templates. The path pattern is its name, so there is no second name to learn. The pattern is the same text as in the declaration, so a search finds both.

Bothy cannot check a name that is not a constant, such as `{{form .Name}}`. Bothy does not refuse this, because a template that shows a list of different actions is useful. `go run . describe` lists each such call, with its file and line, under "Not checked".

### 5. One Shape for Each Subject File

This is a rule for the layout, not new code. A subject is one kind of data and what you do with it: trips, kit, invoices.

```txt
myapp/
    main.go       New, services, one call for each subject, the menu, Run
    trips.go      One subject
    kit.go        One subject
    overview.go   A page that uses more than one subject
    views/        Templates, if you use them
    static/
```

Each subject file has five parts, in this order:

1. **Data.** The struct of the table, and the structs of the inputs and of the page parameters.
2. **Handles.** One struct with a field for each table, action and page that other files can use, and a field for each service that the bodies use.
3. **Contents.** One function, `addTrips`, that declares everything. Each declaration is one line: a name, a path, a policy, a method. There are no bodies here.
4. **Actions.** One method for each action, in the order of the contents.
5. **Pages.** One method for each page, in the order of the contents.

The contents are the important part. They read as a list of routes, and a reviewer can examine all policies of a subject in ten lines:

```go
func addTrips(app *bothy.App) *Trips {
	t := &Trips{rows: bothy.OpenTable[Trip](app, "trips")}
	t.Add    = bothy.Action(app, "add_trip", "Add a trip.", bothy.SignedIn, t.add)
	t.Remove = bothy.Action(app, "remove_trip", "Remove a trip and its kit.", bothy.SignedIn, t.remove, bothy.AskHuman(t.explainRemove))
	t.List   = app.Page("/trips", "Trips", bothy.SignedIn, t.list)
	t.Show   = bothy.PageFor(app, "/trips/{id}", "Trip", bothy.SignedIn, t.show)
	return t
}
```

The bodies are methods on the handle struct. A method can use `t.Show` and `t.Add` even if they are declared after it in the contents, because the bodies run only when a request arrives.

Rules for the dependencies:

- A subject gets the handles of another subject as an argument: `addKit(app, trips)`. This is the current rule of `docs/services.md`, applied to handles.
- A dependency goes in one direction. If trips need kit and kit needs trips, the page that needs both goes in a third file, such as `overview.go`. Go then shows the order in `main`, and refuses a variable that is used before it is made.
- Fields that other files use start with a capital letter. Fields only for the bodies do not.

When to use this shape: when the app has more than one subject. The examples `notes` and `gallery` stay as one `main.go` with closures. A small app does not need a table of contents.

`bothy.Manage` returns a handle struct of the same kind, so that a managed subject can go in the menu and other subjects can link to it:

```go
type Managed[T any] struct {
	*Table[T]                   // Embedded, so trips.Count(...) still works.
	List *Route
	Show *RouteFor[RowRef]
}
```

### 6. The Source Line in Each Declaration

Each declaration records the file and line that called it (`runtime.Caller`). Bothy uses this in two places:

- Each error at the start names the line: `trips.go:31: page /trips/{id} has {id}, but TripRef has no field id`.
- `go run . describe` groups the declarations by file. The output is then the same list as the contents in each subject file, so a reviewer can compare the two.

## A Full Example

The trips example, in the new shape. `trips.go`:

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
	Name   string `max:"80" unique:"nocase"`
	Hut    string `max:"80"`
	Leaves string `label:"Leaves on" kind:"date"`
	Status string `options:"Idea|Booked|Complete"`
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
	t.Add    = bothy.Action(app, "add_trip", "Add a trip.", bothy.SignedIn, t.add)
	t.Remove = bothy.Action(app, "remove_trip", "Remove a trip and its kit.", bothy.SignedIn, t.remove, bothy.AskHuman(t.explainRemove))
	t.List   = app.Page("/trips", "Trips", bothy.SignedIn, t.list)
	t.Show   = bothy.PageFor(app, "/trips/{id}", "Trip", bothy.SignedIn, t.show)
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
	return fmt.Sprintf("Remove the trip %s and all of its kit.", trip.Data.Name)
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
		ui.Facts(ui.Pair{Name: "Hut", Value: trip.Data.Hut}, ui.Pair{Name: "Leaves", Value: trip.Data.Leaves}),
	), nil
}
```

`main.go`:

```go
func main() {
	app := bothy.New("Trips")
	bothy.AddAccounts(app)

	trips := addTrips(app)
	kit := addKit(app, trips)
	home := addOverview(app, trips, kit)

	app.Menu(home, trips.List, kit.List)
	app.Run()
}
```

`main` is now the map of the app. It shows each subject, the order of the dependencies and the menu, in nine lines.

## How the Principles Judge It

| Principle | Test | Result |
|---|---|---|
| 1. Say It One Time | If a rule changes, how many places must you edit? | One. A path, a name or a policy is written in the contents. Links, forms and the menu follow the handle. Today a changed path must also be changed in each `h.Href` |
| 2. Safe by Default | If you forget it, is the app less safe? | No change. `Link` hides a link that the user cannot open, the same as `Form`. The policy is still necessary in each declaration |
| 3. Fail at the Start | Does the app start after a spelling mistake? | Better. Six of the seven rows in [The Problem](#the-problem) now fail at compile time or at the start. `Fix` and `Fill` in Go code still wait for a request |
| 4. One Door | Can one caller do what the policy refuses another? | No change. The action is the same for a form, the API and MCP |
| 5. The Server Decides | Does a changed value pass? | Better. Page parameters get the same checks as the input of an action |
| 6. HTML First | Does it work without JavaScript? | No change. A link is still a normal `<a>` |
| 7. Store Facts | Can two places disagree? | No change |
| 8. One File to Run | One program? | No change. No new dependency |
| 9. Use What People Know | Can a Go developer read it? | Yes. A handle is a Go variable. A method is a Go method. Two new words: `PageFor` and `Template` |
| 10. Say What Is True | Would the docs surprise a user? | The docs must say which template calls are not checked. `describe` lists them |

## The Four Questions

**1. Which real app needs it, and what does the code look like without it?**
Each example with more than one page. In `examples/timesheet`, `"add_entry"` and `"remove_entry"` are written in Go and in two templates. A change of the name compiles and starts, and then each page fails. In `examples/trips`, the menu is a list of strings that Bothy does not check.

**2. Which principle does it help, and which one does it cost?**
It helps 1, 3 and 5. It costs 9 a little: two new words, and a handle type with two type parameters that a developer writes in the handle struct.

**3. What occurs if a developer forgets it, or writes it incorrectly?**
- If they do not keep the handle, they cannot make a form or a link. The compiler tells them.
- If they keep the handle in a struct field and forget to assign it, the field is `nil`, and the first request that uses it panics. Go does not find a field that is not assigned. A test that opens each page finds it. We can add a helper for this test to the testing docs.
- If they write a path with braces in `app.Page`, the app stops at the start and says to use `PageFor`.
- If the parameter struct does not match the path, the app stops at the start.

**4. What can we remove now that it exists?**
- `c.Form(string)` and `c.DialogForm(label, string)`. Removed in step 2.
- `c.View(string, data)` and the `Menu []string` field. Removed in steps 3 and 4.
- `c.Param`. A page reads its parameters from the struct.
- The panic in `c.Form` for a missing action, and its test.
- The advice in the docs to build paths with `+` and to escape them.

## What This Does Not Solve

- **Field names in `Fix` and `Fill` in Go code.** They are strings, and Bothy checks them when the form is first shown. A typed field reference would need a function for each field, or reflection on a field pointer. Both are more difficult to read than the string. We keep the string.
- **The data of a template.** `timesheet.Show(c, data)` takes `any`. Bothy could check `.Field` chains against a type, but `range`, `with` and `$` change the type of `.`, and a partial check gives a false feeling of safety. We leave this for a separate proposal.
- **A struct field that is not assigned.** See question 3.
- **A path in `h.Href` that the developer writes by hand.** It still works, and Bothy does not check it. The docs will use `Href` from a handle in each sample.

## What We Do Not Add

- **A router object or groups of routes with one policy.** A shared policy for a group moves the policy away from the page. A reviewer must then read two places to know who can open one page (principle 2). Each declaration keeps its own policy.
- **Controllers, or a struct that Bothy fills by reflection.** The handle struct is normal Go, and the developer assigns each field. Bothy does not read it.
- **Code generation.** It needs a build step (principle 8), and the generated code is a second copy of the declaration.
- **Names for routes.** The handle is the name in Go, and the path pattern is the name in a template. A third name would be a second thing to keep the same.

## Plan

Each step can be merged alone. Each step keeps the current API until the last step.

1. **Source lines.** Done. Record the caller in each declaration. Put the line in each error at the start, and group `describe` by file. No change to the API.
2. **Handles for actions.** Done. `Action` returns `*Act[In, Out]`. `Form` and `DialogForm` accept only a handle. Templates keep the name of the action. Bothy is at version 0, so we changed the signature at once and did not keep the string form for a release. A signature that accepts `any` would hide what the function needs. `MachinesOnly` is not checked by the compiler. See the correction in [section 1](#1-declarations-return-handles).
3. **Routes.** Done. `app.Page` returns `*Route`. Added `PageFor`, `RouteFor[P]`, `Href`, `Link` and `app.Menu(...)`. The field `Menu` is removed at once, not renamed for a release, for the same reason as in step 2. The typed menu needs the handle of the list from `Manage`, so `Manage` returns `*Managed[T]` in this step. `Managed[T]` embeds `*Table[T]`, not a field `Table`, so `trips.Count(...)` still works.
4. **Templates.** Done. Added `app.Template`, the check of the parse tree at the start, `href`, and `not_checked` in `describe`. `c.View` is removed at once, as in steps 2 and 3. The check also covers the names of parts and the tones of `badge`, because they are constant names of the same kind.
5. **Manage.** Done in step 3.
6. **Docs and examples.** Done. `docs/structure.md` has the five parts, the rules for dependencies and how to compare `describe` with the contents. `examples/trips` has `main.go`, `kit.go` and `overview.go`. Trips stay a `Manage` section. At first this was because a `ref` field got its list of choices only from a table that `Manage` made. `Table.Choices` removes that limit, so any table can now be the target of a `ref` in a form. `examples/timesheet` has `main.go` and `entries.go`. `AGENTS.md` has the shape as step 5 of its work order.
7. **Remove.** Remove the string forms after one release, as in question 4.
