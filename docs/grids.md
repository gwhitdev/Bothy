# Grids

- [Introduction](#introduction)
- [Showing a Grid](#showing-a-grid)
- [Grid Options](#grid-options)
- [Private Rows](#private-rows)

## Introduction

A grid shows a table with search, sort and pages. The state is in the address, so the Back button works and a user can share a link. On a phone, each row becomes a card.

## Showing a Grid

```go
trips.Grid(c, bothy.Grid[Trip]{
	Caption: "Trips",
	Search:  []string{"name", "hut"},
	Sort:    "leaves",
	Columns: []bothy.Column[Trip]{
		{Title: "Name", Sort: "name", Cell: func(t bothy.Row[Trip]) any {
			return h.Link(h.Href("/trips/"+t.ID), t.Data.Name)
		}},
		{Title: "Leaves on", Sort: "leaves", Cell: func(t bothy.Row[Trip]) any { return t.Data.Leaves }},
		{Title: "Status", Cell: func(t bothy.Row[Trip]) any { return ui.Badge(ui.Info, t.Data.Status) }},
	},
})
```

`Cell` returns text, a number or HTML. Set `Number: true` to align a column to the right.

## Grid Options

| Field | Use |
|---|---|
| `Caption` | The name of the table for a screen reader. It is necessary |
| `Columns` | The columns |
| `Search` | The text fields to search. If it is empty, there is no search box |
| `Sort` | The first order. `-created` puts the newest first |
| `Filter`, `Args` | An SQL condition that always applies |
| `PerPage` | The rows on a page. The default is 20 |
| `Name` | Necessary if a page has two grids |
| `Empty` | What to show when there are no rows |

A user can sort only by a field that you put in `Sort` of a column.

## Private Rows

Use `Filter` to show each user only their own rows:

```go
type Task struct {
	Owner string `ref:"accounts cascade" private:""`
	Title string `max:"120"`
}

func myTasks(c *bothy.Ctx, tasks *bothy.Table[Task]) h.Node {
	return tasks.Grid(c, bothy.Grid[Task]{
		Caption: "My tasks",
		Filter:  "owner = ?",
		Args:    []any{c.User.ID},
		Columns: []bothy.Column[Task]{
			{Title: "Task", Cell: func(t bothy.Row[Task]) any { return t.Data.Title }},
		},
	})
}
```

> [!WARNING]
> The filter hides rows on the page only. Each action must also check the owner. See [Authorization](authorization.md#checking-one-row).
