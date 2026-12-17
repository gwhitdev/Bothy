# JavaScript

- [Introduction](#introduction)
- [Adding a Script](#adding-a-script)
- [Running Actions](#running-actions)
- [Mounting Elements](#mounting-elements)
- [Available Functions](#available-functions)
- [Search Forms](#search-forms)

## Introduction

Most apps need no JavaScript of their own. Bothy includes a small library that makes links, forms and searches change the page in place. If JavaScript is off, the browser loads full pages, and the app still works.

For a form that calculates or shows fields, use a [reactive form](reactive-forms.md). It needs no JavaScript.

## Adding a Script

Put your code in `app.Script`. In a larger app, read it from a file with `embed`.

```go
app.Script = `bothy.mount("[data-copy]", button => {
	button.onclick = () => navigator.clipboard.writeText(button.dataset.copy);
});`
```

The browser blocks inline scripts and scripts from other sites. To use a library, put its file in your [static files](structure.md#static-files) and load it with `import()`.

## Running Actions

`bothy.do` runs an action and returns its result:

```js
const trip = await bothy.do("add_trip", { name: "Ogwen", leaves: "2027-02-12" });
```

It uses the session of the user, with the same policy and checks as the form. If the action fails, it throws an error:

```js
try {
  await bothy.do("add_trip", {});
} catch (error) {
  console.log(error.status, error.message, error.fields.name);
}
```

## Mounting Elements

The page changes without a full load, so a script that runs one time does not see new elements. `bothy.mount` runs your function for each match, now and later. Return a function to clean up when the element goes away.

```js
bothy.mount("[data-clock]", element => {
  const timer = setInterval(() => { element.textContent = new Date().toLocaleTimeString(); }, 1000);
  return () => clearInterval(timer);
});
```

Put `data-mine` on an element that only your script changes. An update of the page then leaves it as it is:

```go
h.Div(h.On("data-clock", true), h.On("data-mine", true))
```

## Available Functions

| Function | Use |
|---|---|
| `bothy.do(name, input)` | Run an action |
| `bothy.go(url)` | Open a page of the app |
| `bothy.refresh()` | Get this page again |
| `bothy.toast(text)` | Show a short message |
| `bothy.mount(selector, fn)` | Run a function for each matching element |

## Search Forms

Add `data-search` to a form with the method `get`. The page then updates while the user types.

```go
h.El("form", h.A("method", "get"), h.A("action", c.Path()), h.On("data-search", true),
	h.El("input", h.A("type", "search"), h.A("name", "q"), h.A("value", c.Query("q")), h.A("aria-label", "Search")),
	h.El("button", h.A("type", "submit"), "Search"))
```

A [grid](grids.md) has this search already.
