# Release Notes

- [Version Policy](#version-policy)
- [Version 0](#version-0)
    - [17 December 2026](#17-december-2026)
    - [16 December 2026](#16-december-2026)
    - [Known Limits](#known-limits)

## Version Policy

Bothy is at version 0. A function can change its name or its behavior between two releases. Each such change is in this file.

Before you update an app, read this page and make a [backup](database.md#backups).

## Version 0

The newest changes are first.

### 17 December 2026

Changed:

- `bothy.Action` returns a handle, `*bothy.Act[In, Out]`. `c.Form` and `c.DialogForm` take the handle, not the name. To update an app, keep the result of `bothy.Action` in a variable, and give the variable to `c.Form`. Templates still use the name: `{{form "add_trip"}}`.
- A mistake at the start names the file and line of the app: `bothy: trips.go:31: action add_trip has no description`.
- The output of `describe` has `at` for each page and action, and `files`, the declarations of each file.
- `AddAccounts` returns the handles `SignIn` and `SignOut`.
- `app.Page` returns a handle, `*bothy.Route`. A path with `{name}` needs [`bothy.PageFor`](pages.md#parameters) and a struct for the parameters. `app.Page` with braces stops the app at the start.
- The field `app.Menu` is now a method that takes page handles: `app.Menu(home, trips.List)`. A path in the menu that does not exist was ignored. Now it does not compile.
- `c.View(name, data)` is removed. Get a handle with `app.Template("trips.html")`, and call `Show(c, data)`. `app.View` returns the handle of its page.
- Bothy checks the constant names in templates when the app starts: actions, fields of `fix` and `fill`, files, parts, paths of `href` and tones of `badge`. A mistake stops the app with the file, the line and the column.
- `Manage` returns `*bothy.Managed[T]`. It has all methods of the table, and the handles `List` and `Show`. Where a function needs a `*bothy.Table[T]`, give it `.Table`.

New:

- [The shape of a subject file](structure.md#the-shape-of-a-subject-file) for a larger app. `examples/trips` and `examples/timesheet` use it.
- `Table.Choices`: a table from `OpenTable` can give the list for a field with `ref`. A form with a `ref` to a table without choices now stops the app at the start. Before, it showed a box for an ID.
- `href` for templates: `{{href "/trips/{id}" .ID}}`.
- `not_checked` in the output of `describe`: the calls in templates that Bothy cannot check.
- `Href` and `Link` on a page handle. `Link` shows nothing if the user cannot open the page.

- [owned rows](authorization.md#owned-rows), with the tag `owner`, `:me` in SQL and `c.AllOwners`
- [reactive forms](reactive-forms.md), with `show`, `computed` and `React`
- [templates](templates.md), with `app.Templates`, `app.Template` and `app.View`
- [parts](live-updates.md#parts) that update alone, with `c.Part`
- a page about [sharing services](services.md)
- `FormOnly()` for an action that only a form can use

Changed:

- Bothy signs the values from `Fix`. A `POST` to `/do/` without a signature from the page gets the status 409. Use `/api/` in scripts.
- The table `tokens` of `AddAccounts` has an owner. SQL on it needs `:me`.

### 16 December 2026

The first public version:

- actions that work as a form, a JSON API and an MCP tool
- SQLite with automatic changes to tables
- live pages
- the `ui` package and data grids
- accounts, sessions and API tokens
- a sample deployment with Docker and Caddy

### Known Limits

- Bothy runs on one server.
- There is no file upload, no email and no password reset by email.
- There is no OAuth for MCP clients. They use a bearer token.
- Nobody independent has examined the security.
