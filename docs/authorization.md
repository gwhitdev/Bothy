# Authorization

- [Introduction](#introduction)
- [Policies](#policies)
    - [Writing Policies](#writing-policies)
- [What a Policy Changes](#what-a-policy-changes)
- [Checking One Row](#checking-one-row)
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

## Checking One Row

A policy does not see the input of an action. If a user can change only some rows, check that in the action:

```go
type Task struct {
	Owner string `ref:"accounts cascade"`
	Title string
	Done  bool
}
type TaskID struct{ ID string }

func doneAction(tasks *bothy.Table[Task]) {
	bothy.Action(app, "finish_task", "Finish one of your tasks.", bothy.SignedIn,
		func(c *bothy.Ctx, in TaskID) (bothy.Row[Task], error) {
			if tasks.Count(c, "id = ? and owner = ?", in.ID, c.User.ID) == 0 {
				return bothy.Row[Task]{}, bothy.Fail(404, "This task does not exist.")
			}
			return tasks.Change(c, in.ID, func(t *Task) error { t.Done = true; return nil })
		})
}
```

Return 404, not 403. A 403 tells the user that the ID is real.

> [!WARNING]
> This is the check that people forget most. A user can change a hidden `id` field in the browser.

## Reviewing Policies

Print each page and action with its policy:

```sh
go run ./examples/trips describe
```

Read this list before each release.
