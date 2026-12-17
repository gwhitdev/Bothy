# Templates

- [Introduction](#introduction)
- [Creating Templates](#creating-templates)
- [Showing Templates](#showing-templates)
- [Checks at the Start](#checks-at-the-start)
- [Displaying Data](#displaying-data)
- [Available Functions](#available-functions)
    - [Form Options](#form-options)
    - [Your Own Functions](#your-own-functions)
- [Sharing Parts](#sharing-parts)
    - [Layouts](#layouts)
- [Using Go Components](#using-go-components)
- [Changing Templates While You Work](#changing-templates-while-you-work)
- [Scripts and Styles](#scripts-and-styles)

## Introduction

You can write a page as an HTML file. A template uses the same forms, dialogs and live updates as [Go functions](html.md). Use the way that you prefer, and mix them in one app.

Bothy uses `html/template` from the Go standard library. It escapes each value for its position.

## Creating Templates

Put the files in a folder, such as `views`. Then tell the app:

```go
//go:embed views
var files embed.FS

func addTemplates() {
	app.Templates(files, "views")
}
```

With `embed`, the templates are in the program, so the deployment stays one file.

This is `views/trips.html`:

```html
<h1>Trips</h1>

<ul class="list">
	{{range .}}
		<li data-key="{{.ID}}">{{.Data.Name}}</li>
	{{else}}
		<li>No trips yet</li>
	{{end}}
</ul>

{{dialog "Add trip" "add_trip"}}
```

Put `data-key` on each repeated element. A [live page](live-updates.md#keys) needs it.

## Showing Templates

`app.Template` returns the handle of a file. If the file does not exist, the app does not start. `Show` returns the result of a page:

```go
list := app.Template("trips.html")

app.Page("/trips", "Trips", bothy.SignedIn, func(c *bothy.Ctx) (h.Node, error) {
	return list.Show(c, trips.All(c))
})
```

The second value is the dot in the template. For more than one value, use a map or a struct:

```go
plan := app.Template("plan.html")

app.Page("/plan", "Plan", bothy.SignedIn, func(c *bothy.Ctx) (h.Node, error) {
	return plan.Show(c, map[string]any{
		"Trips": trips.All(c),
		"Total": trips.Count(c, "1"),
	})
})
```

For a page that needs no data, use `app.View`. The dot is then the `Ctx`. It returns the handle of the page, for the [menu](pages.md#the-menu).

```go
about := app.View("/about", "About", bothy.Public, "about.html")
```

## Checks at the Start

When the app starts, Bothy reads each template and checks each name that is a constant string:

| In a template | Bothy checks |
|---|---|
| `{{form "add_trip"}}`, `{{dialog "Add" "add_trip"}}` | The action exists, and a form can show it |
| `(fix "id" .ID)`, `(fill "day" .Today)` | The action of the form has this field, and it is not computed |
| `{{template "parts/card.html" .}}` | The file exists |
| `{{part "totals" "totals.html" .}}`, `later` | The name of the part is correct, and the file exists |
| `{{href "/trips/{id}" .ID}}` | A page has this path, and the number of values is correct |
| `{{badge "good" "Paid"}}` | The tone exists |

A mistake stops the app with the file, the line and the column:

```txt
panic: bothy: views/parts/entry.html:6:3: dialog remove_entyr: there is no such action
```

Bothy cannot check a name that is not a constant, such as `{{form .Action}}`. It permits it, because a list of different forms is useful. `app describe` lists each such call under `not_checked`, with its file and line. The names of fields in your data, such as `{{.Name}}`, are not checked at the start.

The template gives only the content. Bothy adds the header, the menu and the styles.

## Displaying Data

```html
<p>{{.Name}} leaves on {{.Leaves}}.</p>

{{if eq .Status "Booked"}}
	{{badge "good" "Booked"}}
{{end}}

<a href="{{href "/trips/{id}" .ID}}">Open</a>
```

`href` makes the address of a page from its path and its values, in the order of the braces. It escapes each value. The path is the same text as in `bothy.PageFor`, so a search finds both.

If a field of the data does not exist, the user gets an error page, and the log has the details. The user never sees half a page.

## Available Functions

| Function | Use |
|---|---|
| `form "add_trip"` | Show the [form](actions.md#showing-forms) of an action |
| `dialog "Add trip" "add_trip"` | Show a button that opens the form |
| `part "totals" "totals.html" .` | Show a template that [updates alone](live-updates.md#parts) |
| `later "totals" "totals.html" .` | Load a slow template after the page |
| `badge "good" "Paid"` | Show a badge |
| `time .Created`, `ago .Created` | Show a time |
| `user` | The user, such as `{{user.Name}}` |
| `href "/trips/{id}" .ID` | The address of a page |
| `param "id"`, `query "q"` | A part of the address |
| `node .Chart` | Show HTML from a Go function |

### Form Options

Put each option between parentheses:

```html
{{form "pack_item" (fix "id" .ID) (button "Pack") (class "second")}}
{{dialog "Remove" "remove_trip" (fix "id" .ID) (say "Remove this trip?") (class "danger")}}
```

The options are `fix`, `fill`, `button`, `say` and `class`. If the policy does not permit the user, the form does not show.

### Your Own Functions

Set `app.Funcs` before you call `Templates`:

```go
app.Funcs = map[string]any{
	"kilograms": func(grams int) string { return fmt.Sprintf("%.1f kg", float64(grams)/1000) },
}
```

```html
<p>{{kilograms .Weight}}</p>
```

## Sharing Parts

Each file in the folder `parts` is available to all templates:

```html
{{range .Trips}}
	{{template "parts/trip.html" .}}
{{end}}
```

### Layouts

A layout is a part with blocks. This is `views/parts/two-columns.html`:

```html
<div class="columns">
	<div>{{block "main" .}}{{end}}</div>
	<aside>{{block "side" .}}<p>No notes.</p>{{end}}</aside>
</div>
```

A page fills the blocks, then calls the layout:

```html
{{define "main"}}<h1>{{.Name}}</h1>{{end}}
{{define "side"}}<p>{{.Notes}}</p>{{end}}
{{template "parts/two-columns.html" .}}
```

The blocks of one page do not change another page.

## Using Go Components

A Go function can make a part of the page that is difficult in HTML, such as a [grid](grids.md). Give it to the template:

```go
app.Page("/report", "Report", bothy.SignedIn, func(c *bothy.Ctx) (h.Node, error) {
	return report.Show(c, map[string]any{
		"Chart": ui.Bars("Trips", ui.Bar{Name: "Booked", Value: 4}, ui.Bar{Name: "Idea", Value: 9}),
	})
})
```

```html
<h1>Report</h1>
{{node .Chart}}
```

## Changing Templates While You Work

Read the files from the disk, and set `BOTHY_DEV=1`. Each page then uses the newest file, with no build and no restart.

```go
if os.Getenv("BOTHY_DEV") == "1" {
	app.Templates(os.DirFS("."), "views")
} else {
	app.Templates(files, "views")
}
```

> [!WARNING]
> Do not set `BOTHY_DEV` in production. Each page is then slower, and a mistake in a file shows only when a user opens the page. Bothy runs the checks at the start again for each page, so a mistake shows as an error page while you work.

## Scripts and Styles

The browser blocks inline scripts and styles. If a template has `onclick`, `style=""`, `<style>` or an inline `<script>`, the app does not start. Put the code in `app.Script` and `app.Style`, or in a [static file](structure.md#static-files).
