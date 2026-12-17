# Authorization

- [Introduction](#introduction)
- [Policies](#policies)
    - [Writing Policies](#writing-policies)
- [What a Policy Changes](#what-a-policy-changes)
- [Owned Rows](#owned-rows)
    - [SQL on Owned Tables](#sql-on-owned-tables)
    - [Rows of All Users](#rows-of-all-users)
    - [Other Rules for a Row](#other-rules-for-a-row)
- [Reviewing Policies](#reviewing-policies)

## Introduction

A policy says who can open a page or do an action. Each page and each action must have one. If you forget it, the app does not start.

## Policies

| Policy | Who |
|---|---|
| `bothy.Public` | Everyone |
| `bothy.SignedIn` | Each user who is signed in |
| `bothy.Role("admin")` | Each user with the role |
| `bothy.Allow(name, check)` | Your own rule |

### Writing Policies

```go
warden := bothy.Allow("warden-in-summer", func(c *bothy.Ctx) bool {
	month := time.Now().Month()
	return slices.Contains(c.User.Roles, "warden") && month >= time.May && month <= time.September
})

app.Page("/stove", "Stove", warden, func(c *bothy.Ctx) (h.Node, error) {
	return h.P("The stove works."), nil
})
```

A policy can read tables, but it cannot change them. Keep it fast, because it runs often.

## What a Policy Changes

If a policy refuses a user:

- the page shows an error, or the sign-in page if nobody is signed in
- the menu does not show the page
- `c.Form` shows nothing
- the API returns 403, and MCP does not list the tool

You do not write an `if` around each button.

## Owned Rows

A policy says who can do an action. It does not say *which rows* they can use. For private rows, put `owner` on a field of the table:

```go
type Task struct {
	Person string `owner:"" ref:"accounts cascade"`
	Title  string `max:"120"`
	Done   bool
}
type TaskID struct{ ID string }

func taskActions(tasks *bothy.Table[Task]) {
	bothy.Action(app, "add_task", "Add a task.", bothy.SignedIn,
		func(c *bothy.Ctx, in Task) (bothy.Row[Task], error) { return tasks.Add(c, in) })

	bothy.Action(app, "finish_task", "Finish one of your tasks.", bothy.SignedIn,
		func(c *bothy.Ctx, in TaskID) (bothy.Row[Task], error) {
			return tasks.Change(c, in.ID, func(t *Task) error { t.Done = true; return nil })
		})
}
```

You write no check. In a request, the table contains only the rows of the user:

- `All`, `Where`, `Get`, `Count` and `Grid` show only those rows.
- `Change` and `Remove` return 404 for the row of a different user.
- `Add` sets the owner. A form or a script cannot set it.
- A `ref` to an owned table accepts only a row of the same user.
- If nobody is signed in, the table is empty.

[Managed sections](manage.md), the API and AI agents get the same protection.

### SQL on Owned Tables

Bothy refuses SQL that uses an owned table without `:me`. The value of `:me` is the ID of the user.

```go
open := bothy.Query[int](c, "select count(*) from tasks where person = :me and done = ?", false)
```

> [!WARNING]
> Bothy checks that `:me` is in the SQL. It cannot check that it is in the correct place. With a join, read the query again and make sure that it limits each owned table.

### Rows of All Users

An admin page can need all rows. Say so in the code, and give the page a strict policy:

```go
app.Page("/all-tasks", "All tasks", bothy.Role("admin"), func(c *bothy.Ctx) (h.Node, error) {
	total := 0
	c.AllOwners(func() {
		total, _ = bothy.One[int](c, "select count(*) from tasks")
	})
	return h.P(total, " tasks"), nil
})
```

To review an app, search its code for `AllOwners`.

Code outside a request, such as a [job](scheduling.md) or a call with `nil`, sees all rows.

### Other Rules for a Row

If the rule is not "one owner", check it in the action:

```go
type Close struct{ ID string }

func closeAction() {
	bothy.Action(app, "close_trip", "Close a trip that you lead.", bothy.SignedIn,
		func(c *bothy.Ctx, in Close) (bothy.Row[Trip], error) {
			if bothy.Query[int](c, "select count(*) from leaders where trip = ? and person = ?", in.ID, c.User.ID)[0] == 0 {
				return bothy.Row[Trip]{}, bothy.Fail(404, "This trip does not exist.")
			}
			return trips.Change(c, in.ID, func(t *Trip) error { t.Status = "Closed"; return nil })
		})
}
```

Return 404, not 403. A 403 tells the user that the ID is real.

## Reviewing Policies

Print each page and action with its policy:

```sh
go run ./examples/trips describe
```

Each page and action has `at`, the file and line that declared it. The part `files` lists the tables, actions, pages, migrations and jobs of each file, in the order of the declarations, with the policy of each one:

```json
"files": {
  "examples/trips/kit.go": [
    "41: table kit",
    "42: action add_kit: signed-in",
    "43: action pack_kit: signed-in",
    "44: action remove_kit: signed-in",
    "45: page /kit: signed-in",
    "46: page /trips/{id}/kit: signed-in"
  ],
  "examples/trips/overview.go": [
    "17: page /: signed-in"
  ]
}
```

`not_checked` lists each call in a template with a name that Bothy cannot check at the start. See [Templates](templates.md#checks-at-the-start).

A declaration that comes from `Manage` or `AddAccounts` has the line of that call. `(bothy)` is for the parts that Bothy adds itself, such as the page for approvals.

Read this list before each release.
