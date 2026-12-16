# UI Components

- [Introduction](#introduction)
- [Page Structure](#page-structure)
- [Showing Information](#showing-information)
    - [Empty Lists](#empty-lists)
- [Dialogs](#dialogs)
- [Menus and Help](#menus-and-help)
- [Tabs and Accordions](#tabs-and-accordions)
- [Changing the Look](#changing-the-look)

## Introduction

The package `ui` has accessible components. They use native elements, such as `<dialog>` and `popover`, so the keyboard and the screen reader work correctly. They have light and dark colors.

To see them all, run `go run ./examples/gallery`.

## Page Structure

```go
h.Group(
	ui.Crumbs(ui.Crumb{Href: "/trips", Text: "Trips"}, ui.Crumb{Text: "Ogwen"}),
	ui.Head("Ogwen", ui.LinkButton("/trips/new", "New trip")),
	ui.Columns(
		ui.Card("Hut", h.P("Ogwen Cottage")),
		ui.Card("Kit", ui.Progress("Packed", 7, 10)),
	),
)
```

| Component | Use |
|---|---|
| `Head` | The title of the page, with buttons |
| `Crumbs` | The position of the page in the app |
| `Card` | A group with a border |
| `Columns`, `Row`, `Stack` | Position parts side by side, on a line or below each other |

## Showing Information

```go
h.Group(
	ui.Stats(ui.Stat{Name: "Guests", Value: "14", Note: "of 18 beds"}),
	ui.Facts(ui.Pair{Name: "Height", Value: "640 m"}),
	ui.Badge(ui.Good, "Paid"),
	ui.Alert(ui.Warn, "Strong wind on Friday", h.P("Look at the forecast.")),
	ui.Bars("Guests by month", ui.Bar{Name: "May", Value: 41}, ui.Bar{Name: "June", Value: 86}),
	ui.Time(time.Now()),
)
```

The tones are `Neutral`, `Info`, `Good`, `Warn` and `Bad`. The text must also give the meaning, because some people do not see the color.

`Bars` is a real table, so a screen reader can read each value. `Time` shows the time in the time zone of the browser.

### Empty Lists

```go
ui.Empty("No trips yet", "Add the first trip to start.", c.DialogForm("Add trip", "add_trip"))
```

## Dialogs

For a form, use [`c.DialogForm`](actions.md#showing-forms). For other content, give the dialog and its button the same ID:

```go
h.Group(
	ui.OpenButton("rules", "Show the rules"),
	ui.Dialog("rules", "Rules of the hut", h.P("Use only dead wood.")),
)
```

Escape closes the dialog, and the focus goes back to the button.

## Menus and Help

```go
ui.Row(
	ui.Menu("more", "More", h.Link(h.Href("/export"), "Export")),
	ui.Help("weight-help", "Weight", "The weight of the item with its bag."),
)
```

## Tabs and Accordions

```go
h.Group(
	ui.Tabs("info", "About the hut",
		ui.Tab{Title: "Facts", Body: h.P("640 m")},
		ui.Tab{Title: "Route", Body: h.P("Follow the river.")}),
	ui.Accordion(
		ui.Fold{Title: "Fires", Body: h.P("Use only dead wood.")},
		ui.Fold{Title: "Waste", Body: h.P("Carry it out.")}),
)
```

The arrow keys move between the tabs. If JavaScript is off, all tabs show.

## Changing the Look

The style uses CSS variables. Change them in `app.Style`:

```go
app.Style = `:root {
	--main: light-dark(#5b2a86, #d3b1f2);
	--on:   light-dark(#ffffff, #22102f);
	--lamp: #7fd1c4;
	--wide: 80rem;
}`
```

| Variable | Use |
|---|---|
| `--main`, `--on` | Buttons and links, and the text on a button |
| `--lamp` | The focus and the current page |
| `--bg`, `--panel` | The page and the cards |
| `--ink`, `--soft` | Text, and less important text |
| `--line`, `--edge` | Lines, and the borders of inputs |
| `--font`, `--wide` | The typeface, and the width of the page |

> [!NOTE]
> Check the contrast after you change a color. Text needs a ratio of 4.5 to 1.
