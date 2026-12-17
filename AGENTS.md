# Bothy for coding agents

Read this file, then the files of `examples/trips` (`main.go`, `kit.go`, `overview.go`) and `examples/gallery/main.go`. The folder `docs` explains each subject in full.

If you change Bothy itself, read `docs/principles.md` first. A new function must pass the test of each principle.

## Work in this order

1. Can all permitted users see and change all rows? Then use `bothy.Manage[T]` and stop there.
2. If not, write a struct for the data and call `bothy.OpenTable[T](app, "name")`.
3. Declare each action with `bothy.Action`, and each page with `app.Page`. A path with `{name}` needs `bothy.PageFor` and a struct for the parameters. Give the page handles to `app.Menu`.
4. Keep the handle that `bothy.Action` returns. Show the action with `c.Form(handle)` or `c.DialogForm("Button text", handle)`. In a template, use the name: `{{form "name"}}`. Bothy checks the names in templates at the start.
5. If the app has more than one subject, give each subject its own file, in this order: data, handles, contents, actions, pages. The contents are one function, such as `addKit`, with one line for each declaration. See `docs/structure.md`.
6. Run `go vet ./...` and `go run . describe`. Read the policies in the output. The part `files` lists each declaration with its file and line.

## Signatures

```go
bothy.Action(app, name, about string, who Policy, func(c *Ctx, in In) (Out, error), opts...) *Act[In, Out]
app.Page(path, title string, who Policy, func(c *Ctx) (h.Node, error)) *Route
bothy.PageFor(app, "/trips/{id}", title, who, func(c *Ctx, p TripRef) (h.Node, error)) *RouteFor[TripRef]
app.Menu(home, trips.List) // Only *Route, in order.

// Links. Link shows nothing if the user cannot open the page.
route.Href(), route.Link(c, content...), routeFor.Href(p), routeFor.Link(c, p, content...)
app.Files("/static/", embeddedFS)

// Policies
Public, SignedIn, Role("admin"), Allow("name", func(c *Ctx) bool)

// Action options
HumansOnly(), FormOnly(), MachinesOnly(), ReadOnly(), AskHuman(func(c *Ctx, in In) string), Limit(n, period)

// Sections and accounts
bothy.Manage[T](app, "/trips", "Trips", "trips", policy) *Managed[T] // The table, with List *Route and Show *RouteFor[RowRef].
bothy.AddAccounts(app) *Accounts // Role "admin" manages people.

// Tables. A condition is SQL after "where". It can end with "order by ... limit ...".
t.All(c), t.Where(c, "cond", args...), t.First(c, "cond", args...) (Row[T], bool)
t.Get(c, id) (Row[T], bool), t.Count(c, "cond", args...)
t.Add(c, v), t.Change(c, id, func(*T) error), t.Remove(c, id) // Each returns (Row[T], error).
t.Grid(c, bothy.Grid[T]{Caption, Columns, Search, Filter, Args, Sort, PerPage, Empty})
t.Choices(policy, show *RouteFor[RowRef]) // A form shows a ref to t as a list. show can be nil.
bothy.Column[T]{Title, Sort, Number, Cell: func(Row[T]) any}
Row[T]{ID, Created, Data}

// SQL. The struct fields match the column names: WeightG matches weight_g.
bothy.Query[T](c, "select ...", args...) []T, bothy.One[T](c, "select ...", args...) (T, bool)
c.Exec("update ...", args...) (int64, error)
app.Migrate("unique name", "SQL script"), app.Do(func(c) error), app.Every(period, "name", func(c) error)

// Forms that react: methods on the input struct
func (x *In) React()                                // Sets the fields with computed:"".
func (x *In) React(c *bothy.Ctx, f *bothy.Fields)   // Also: f.Options("field", []bothy.Choice)

// Templates (html/template). Files in "parts/" are for all pages.
app.Templates(files, "views"), app.Template("page.html") *Template, tpl.Show(c, data) (h.Node, error)
app.View(path, title, policy, "page.html") *Route
// In a template: form, dialog, fix, fill, button, say, class, part, later, badge, time, ago, user, href, param, query, node
// {{href "/trips/{id}" .ID}} is the address of a page. Use it, not a path that you join.

// Request
c.User, c.Machine, c.Param("id"), c.Query("q"), c.GoTo("/path"), c.SignIn(userID), c.SignOut()
c.Form(handle, Fix("field", v), Fill("field", v), Choices("field", list), Say("Text"), Button("Text"), FormClass("inline|second|danger"))
c.Toast("Saved."), c.Title("Text"), c.Show("Title", node), c.Part("name", func() h.Node), c.Later("name", func() h.Node), c.AllOwners(func()), c.After(func())

// Errors that the caller can read. All other errors stay in the log.
Fail(404, "This note does not exist."), FieldError("name", "This name is in use.")

// HTML: the functions take strings, nodes and attributes in any order.
h.Div(h.Class("card"), h.H2("Title"), "text"), h.Each(items, fn), h.If(ok, node), h.El("video", ...)
```

## Input fields

These tags also work in a table struct that is the input of an action.

Types: `string`, `bool`, `int`, `int64`, `float64`. All fields are necessary unless they have `optional:""`. A `bool` is always optional.

Tags: `name`, `label`, `help`, `optional`, `min`, `max`, `options:"a|b"`, `pattern`, `kind`.
For text, `min` and `max` count characters.
Kinds for text: `text`, `long`, `email`, `url`, `date`, `secret`.

Form tags: `show:"field=value"`, `show:"field=a|b"`, `computed:""`.

Table tags: `owner`, `unique`, `unique:"nocase"`, `index`, `ref:"table"`, `ref:"table cascade"`, `was:"old_name"`, `private`.
A table field can have any type that works with `encoding/json`. Dates from a form are text, such as "2026-12-31".

## Rules

- A form field with `ref:"table"` needs `Choices` on that table, or a table from `Manage`. The app does not start without it.
- If rows belong to a user, put `owner:""` on a text field of the table. Do not write your own filter for it.
- `Fix` is signed in a form, but the API can send a different value. Use `owner` or `FormOnly()` to protect an item.
- SQL on a table with an owner must limit that table with `:me`. Use `c.AllOwners` only on a page for admins.
- In `React`, accept empty fields. Do not divide by a field before you check it.
- Give `c` to all table methods inside a request. Use `nil` only outside a request.
- Change data only in an action, never in a page.
- SQL must be a constant. Never try to go around this. Use `?` for values.
- A read that fails stops the request. Do not look for an error from `Where` or `Query`.
- Always handle the error from `Add`, `Change`, `Remove` and `Exec`. Return it to show the correct message.
- Do not call another server in an action that changes data. Use `c.After` or `app.Every`.
- Use a part from `ui` before you write your own HTML.
- Put `h.Key(row.ID)` on each repeated element.
- Make a link with `Link` or `Href` from the handle of the page. Do not join a path with `+`.
- Use `AskHuman` for an action that deletes, pays, sends or publishes.
- Use `Limit` on sign-in. Make sign-in `HumansOnly`.
- Do not use `h.Unsafe` with text from a user.
- Put CSS in `app.Style` or in `app.Files`. Inline styles are blocked.
- A wrong declaration stops the app at the start with a message. Read the message and correct the declaration.
