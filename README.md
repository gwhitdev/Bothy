# Bothy

A web framework in Go for people and programs. It includes SQLite, an accessible UI library and an AJAX library. There are no Go packages to install and there is no JavaScript build.

## One struct makes a section of an app

```go
type Trip struct {
	Name   string `max:"80" unique:"nocase"`
	Leaves string `label:"Leaves on" kind:"date"`
	Status string `options:"Idea|Booked|Complete"`
}

func main() {
	app := bothy.New("Trips")
	bothy.AddAccounts(app)
	trips := bothy.Manage[Trip](app, "/trips", "Trips", "trips", bothy.SignedIn)
	app.Menu(trips.List)
	app.Run()
}
```

From this, Bothy makes:

- an SQLite table, and it changes the table when you change the struct
- a page with search, sort and pages, and an edit page for each trip
- forms with checks, in accessible dialogs
- a JSON API and MCP tools for AI agents, with the same policy and checks
- live updates on each open screen
- sign-in, passwords, API tokens and a page to manage people

When you need more control, use the parts below. `Manage` uses the same parts.

## Principles

Bothy has ten [principles](docs/principles.md). Four of them explain most of the design:

- Say it one time. One declaration makes the form, the checks, the API and the AI tool.
- Safe by default, open by name. You must write a name such as `AllOwners` to leave a protection.
- Fail at the start. A wrong declaration stops the app before a user sees it.
- One door for people and programs. A person decides about a step that nobody can undo.

## Documentation

Read it [on GitHub](docs/documentation.md), or as a website with search:

```sh
go run ./docs
```

## Start

You need Go 1.24 and a C compiler (`gcc` or `clang`). The first build compiles SQLite and takes about 30 seconds or more. Later builds are fast.

```sh
go run ./examples/trips     # accounts, two linked tables, SQL, a chart, one file for each subject
go run ./examples/timesheet # private rows, a form that reacts, HTML templates
go run ./examples/gallery   # all UI parts
go run ./examples/notes     # the smallest app
```

Open <http://127.0.0.1:8080>. `trips` and `timesheet` print the admin password one time.

## Data

```go
trips := bothy.OpenTable[Trip](app, "trips")

trips.Where(c, "status = ? order by leaves", "Booked")
trips.Change(c, id, func(t *Trip) error { t.Status = "Complete"; return nil })

type load struct{ Trip string; Grams int }
loads := bothy.Query[load](c, `
	select t.name as trip, sum(k.weight_g) as grams
	from kit k join trips t on t.id = k.trip group by t.id`)
```

- **Plain SQL is live.** SQLite tells Bothy which tables a query reads, also through a view or a join. When one changes, the page updates. You write no cache keys and no events.
- **SQL injection does not compile.** The SQL must be a constant. If you join a string variable into it, Go stops the build. Put values in with `?`.
- **An action is one transaction.** If it returns an error, all its changes go back. Use `c.After` for an email that must go only after the commit.
- **A page is one moment.** All its queries see the same data.
- **A broken `unique` or `ref` rule becomes a form error.** You do not catch it.

Tags: `unique`, `unique:"nocase"`, `index`, `ref:"trips"`, `ref:"trips cascade"`, `was:"old_name"`, `private`. If you remove a field, its column and data stay.

`app.Migrate("name", "SQL")` runs a script one time, for a view, a trigger or FTS5 search. `app backup file.db` copies the database while the app runs. `app.Every(time.Hour, "name", job)` runs a job.

## Private rows

```go
type Entry struct {
	Person string `owner:""`
	Minutes int
}
```

In a request, this table contains only the rows of the user. This is true for pages, forms, the API and AI agents, and you write no check. Bothy refuses raw SQL on the table, unless the SQL has `:me`. See [Authorization](docs/authorization.md#owned-rows).

## Forms that react

```go
type Pack struct {
	Fuel   string `options:"None|Gas"`
	Size   string `options:"100 g|230 g" show:"fuel=Gas"`
	Weight int
	Count  int
	Total  int `computed:""`
}

func (p *Pack) React() { p.Total = p.Weight * p.Count }
```

The total changes while the user types, and the server calculates it again on save. You write no JavaScript. See [Reactive Forms](docs/reactive-forms.md).

## Templates

Write pages with Go functions or as HTML files:

```html
<h1>Trips</h1>
{{range .}}<p data-key="{{.ID}}">{{.Data.Name}}</p>{{end}}
{{dialog "Add trip" "add_trip"}}
```

Bothy checks the names in each template when the app starts, so `{{dialog "Add trip" "add_tirp"}}` stops the app with the file and the line.

See [Templates](docs/templates.md).

## UI

Package `ui`: Head, Card, Columns, Row, Stack, Stats, Facts, Badge, Alert, Empty, Dialog, Menu, Help, Tabs, Accordion, Crumbs, Pages, Progress, Bars, Skeleton, Avatar, Time, LinkButton. `table.Grid(c, ...)` makes a table with search, sort and pages. `c.DialogForm("Add trip", addTrip)` puts a form in a dialog. `addTrip` is the handle that `bothy.Action` returns.

The parts use native elements such as `<dialog>` and `popover`. They have light and dark colors, and they respect reduced motion. Change the look with CSS variables:

```go
app.Style = `:root{ --main: light-dark(#5b2a86, #d3b1f2); --lamp: #7fd1c4 }`
```

## AJAX

You usually write none. Links, forms and searches change the page in place. The focus, the scroll position and the typed text stay. Without JavaScript, the app still works.

```go
c.Later("totals", func() h.Node { return slowChart(c) }) // Loads after the page.
c.Toast("Saved.")
```

For your own script, put it in `app.Script`:

```js
const trip = await bothy.do("add_trip", { name: "Ogwen", leaves: "2027-02-12", status: "Idea" });
// A wrong input throws an ActionError with .status and .fields.

bothy.mount("[data-map]", el => {          // For each match, now and later.
  const map = drawMap(el);
  return () => map.remove();               // Runs when the element goes away.
});
```

Also: `bothy.go(url)`, `bothy.refresh()`, `bothy.toast(text)`. Put `data-mine` on an element that only your script changes.

## A person decides

An agent must not delete data because of one bad prompt. `AskHuman` stops the call until the same user approves it in the browser. Bothy then runs it one time, with the same input. `Manage` uses this for each remove action.

## Rules that Bothy enforces

- Each page and action must have a policy. If one has no policy, the app does not start.
- A page, a policy or a `ReadOnly` action cannot change data. SQLite refuses it.
- All text in HTML is escaped. Inline scripts and inline styles are blocked.
- A request from a different site cannot run an action.
- The API reads tokens only. It ignores cookies.
- A password change ends all other sessions.
- The server listens on your own computer only, until you set `PORT` or `BOTHY_ADDR`.

## Deploy

For a full sample with Docker and automatic HTTPS, see [deploy](deploy/README.md).

```sh
go build -trimpath -ldflags="-s -w" -o app ./examples/trips
```

Copy that one file to the server. Build on the same type of system, or use the `Dockerfile`, which makes a file with no dependencies. Put a proxy with HTTPS in front, such as Caddy. Sign-in needs HTTPS on all hosts except localhost. The proxy must keep the `Host` header.

| Variable | Use |
|---|---|
| `PORT` or `BOTHY_ADDR` | The address. Default: `127.0.0.1:8080` |
| `BOTHY_HOSTS` | Your domain names, with commas. Always set this in production |
| `BOTHY_DATA` | The data folder. Default: `data`. The database is `app.db` |
| `BOTHY_SECRET` | The key for sessions. Default: Bothy makes one in the data folder |
| `BOTHY_PROXY=1` | Read the client address from `X-Forwarded-For`. Set it only behind a proxy |

## Limits

- This is version 0. No independent person has examined its security.
- It is for one server. SQLite has one writer at a time, so actions that change data run one after the other. Keep slow work, such as a call to another server, out of them.
- `Manage` gives the same rights to all users that its policy permits. For data that belongs to one user, put `owner` on a field of the table.
- `c.Part` and `c.Later` run the page function again for each part. Put slow work inside the part.
- There is no file upload, no email, no password reset by email, no OAuth and no translation of the framework text.
- Approvals stop after one hour or when the app restarts.
- The automatic accessibility check finds only some problems. Test with a screen reader too.
- On Windows there is no lock on the data folder. Do not start two copies.

## Licences

Bothy has the MIT licence (`LICENSE`). It includes two parts with their own terms. SQLite is in the public domain. The font Atkinson Hyperlegible Next has the SIL Open Font License (`assets/font-LICENSE.txt`).
