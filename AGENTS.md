# Bothy for coding agents

Read this file, then `examples/trips/main.go` and `examples/gallery/main.go`. The folder `docs` explains each subject in full.

## Work in this order

1. Can all permitted users see and change all rows? Then use `bothy.Manage[T]` and stop there.
2. If not, write a struct for the data and call `bothy.OpenTable[T](app, "name")`.
3. Declare each action with `bothy.Action`, and each page with `app.Page`.
4. Show actions with `c.Form("name")` or `c.DialogForm("Button text", "name")`.
5. Run `go vet ./...` and `go run . describe`. Read the policies in the output.

## Signatures

```go
bothy.Action(app, name, about string, who Policy, func(c *Ctx, in In) (Out, error), opts...)
app.Page(path, title string, who Policy, func(c *Ctx) (h.Node, error))
app.Files("/static/", embeddedFS)

// Policies
Public, SignedIn, Role("admin"), Allow("name", func(c *Ctx) bool)

// Action options
HumansOnly(), MachinesOnly(), ReadOnly(), AskHuman(func(c *Ctx, in In) string), Limit(n, period)

// Sections and accounts
bothy.Manage[T](app, "/trips", "Trips", "trips", policy) *Table[T]
bothy.AddAccounts(app) *Accounts // Role "admin" manages people.

// Tables. A condition is SQL after "where". It can end with "order by ... limit ...".
t.All(c), t.Where(c, "cond", args...), t.First(c, "cond", args...) (Row[T], bool)
t.Get(c, id) (Row[T], bool), t.Count(c, "cond", args...)
t.Add(c, v), t.Change(c, id, func(*T) error), t.Remove(c, id) // Each returns (Row[T], error).
t.Grid(c, bothy.Grid[T]{Caption, Columns, Search, Filter, Args, Sort, PerPage, Empty})
bothy.Column[T]{Title, Sort, Number, Cell: func(Row[T]) any}
Row[T]{ID, Created, Data}

// SQL. The struct fields match the column names: WeightG matches weight_g.
bothy.Query[T](c, "select ...", args...) []T, bothy.One[T](c, "select ...", args...) (T, bool)
c.Exec("update ...", args...) (int64, error)
app.Migrate("unique name", "SQL script"), app.Do(func(c) error), app.Every(period, "name", func(c) error)

// Request
c.User, c.Machine, c.Param("id"), c.Query("q"), c.GoTo("/path"), c.SignIn(userID), c.SignOut()
c.Form("action", Fix("field", v), Fill("field", v), Choices("field", list), Say("Text"), Button("Text"), FormClass("inline|second|danger"))
c.Toast("Saved."), c.Title("Text"), c.Show("Title", node), c.Later("part_name", func() h.Node), c.After(func())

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

Table tags: `unique`, `unique:"nocase"`, `index`, `ref:"table"`, `ref:"table cascade"`, `was:"old_name"`, `private`.
A table field can have any type that works with `encoding/json`. Dates from a form are text, such as "2026-12-31".

## Rules

- `Fix` hides a field. It does not protect it. Check in the action that the user owns the item.
- Give `c` to all table methods inside a request. Use `nil` only outside a request.
- Change data only in an action, never in a page.
- SQL must be a constant. Never try to go around this. Use `?` for values.
- A read that fails stops the request. Do not look for an error from `Where` or `Query`.
- Always handle the error from `Add`, `Change`, `Remove` and `Exec`. Return it to show the correct message.
- Do not call another server in an action that changes data. Use `c.After` or `app.Every`.
- Use a part from `ui` before you write your own HTML.
- Put `h.Key(row.ID)` on each repeated element.
- Use `AskHuman` for an action that deletes, pays, sends or publishes.
- Use `Limit` on sign-in. Make sign-in `HumansOnly`.
- Do not use `h.Unsafe` with text from a user.
- Put CSS in `app.Style` or in `app.Files`. Inline styles are blocked.
- A wrong declaration stops the app at the start with a message. Read the message and correct the declaration.
