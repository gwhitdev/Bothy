# Reactive Forms

- [Introduction](#introduction)
- [Showing Fields](#showing-fields)
- [Calculating Values](#calculating-values)
- [Lists That Depend on Other Fields](#lists-that-depend-on-other-fields)
- [The Order on Save](#the-order-on-save)
- [Limits](#limits)

## Introduction

A reactive form changes while the user types. It can show a field, calculate a total or change a list. You write the rules in Go, on the struct of the [action](actions.md). You write no JavaScript, and the page code does not change.

To see one, run `go run ./examples/timesheet`.

## Showing Fields

The tag `show` gives the condition for a field:

```go
type Stove struct {
	Fuel string `options:"None|Gas|Wood"`
	Size string `options:"100 g|230 g" show:"fuel=Gas"`
	Dry  bool   `label:"The wood is dry" show:"fuel=Wood"`
}
```

The name on the left is the name of the field in the form, not in Go. For more than one value, write `show:"fuel=Gas|Wood"`. For a checkbox, write `show:"dry=true"`.

This uses CSS, so it is instant, and it also works without JavaScript.

A field that does not show is not necessary, and Bothy clears its value. If a program sends a value for it, the program gets an error.

> [!NOTE]
> `show` can look only at a checkbox or at a field with `options`. If you write it incorrectly, the app does not start.

## Calculating Values

Put `computed` on a field, and calculate it in the method `React`:

```go
type Pack struct {
	Weight int `label:"Weight in grams" min:"1"`
	Count  int `min:"1"`
	Total  int `computed:""`
}

func (p *Pack) React() {
	p.Total = p.Weight * p.Count
}
```

The form shows the total, but the user cannot edit it. `React` runs after a short pause in typing, and again on the server before the action. Thus your action always gets the correct total. An API call that sends `total` gets an error.

The method must have a pointer, such as `*Pack`.

> [!WARNING]
> The form is not complete while the user types, so a number can be 0 and text can be empty. Do not divide by a field before you check it.

## Lists That Depend on Other Fields

Use the longer form of `React` to set the options of a list. It can read data, but it cannot change data.

```go
type Booking struct {
	Region string `options:"Snowdonia|Cairngorms"`
	Hut    string
}

func (b *Booking) React(c *bothy.Ctx, f *bothy.Fields) {
	names := bothy.Query[string](c, "select name from huts where region = ? order by name", b.Region)
	var list []bothy.Choice
	for _, n := range names {
		list = append(list, bothy.Choice{Value: n, Label: n})
	}
	f.Options("hut", list)
}
```

When the region changes, the list of huts changes. If the old hut is not in the new list, the user must select again. Bothy checks the value against the list when the user saves.

## The Order on Save

1. Bothy checks the [signature](actions.md#fixed-values) of the fixed values.
2. It checks each field that shows, and clears the others.
3. It runs `React`, then checks the lists.
4. It runs your action.

If a field has an error, `React` and the action do not run.

## Limits

- A calculation needs a connection to the server. Without one, the form still works, and the server calculates on save.
- `React` does not run for a list of rows in one form. Use one form for each row.
- For drag and drop, or a drawing, use [JavaScript](javascript.md#mounting-elements).
