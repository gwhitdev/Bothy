# HTML

- [Introduction](#introduction)
- [Building Elements](#building-elements)
    - [Attributes](#attributes)
- [Lists and Conditions](#lists-and-conditions)
- [Your Own Components](#your-own-components)
- [Escaping](#escaping)

## Introduction

This page shows how to build HTML with Go functions from the package `h`. The compiler finds your mistakes, and all text is escaped. If you prefer HTML files, use [templates](templates.md).

## Building Elements

There is a function for each common element. Give it attributes, text and other elements, in any order.

```go
h.Section(h.Class("card"), h.ID("next"),
	h.H2("Next trip"),
	h.P("Leaves on ", h.Strong("12 February")))
```

Numbers become text. `nil` shows nothing. The function for `<a>` has the name `h.Link`.

For an element without a function, use `h.El`:

```go
h.El("figure", h.Img(h.A("src", "/static/hut.jpg"), h.A("alt", "The hut in snow")))
```

### Attributes

`h.A` makes any attribute. `h.On` makes an attribute with no value, if the condition is true.

```go
h.El("button", h.A("type", "button"), h.On("disabled", true), "Pack")
```

`h.Class`, `h.ID`, `h.Href` and `h.Key` are short forms.

## Lists and Conditions

```go
h.Group(
	h.Each(trips.All(c), func(t bothy.Row[Trip]) h.Node { return h.P(t.Data.Name) }),
	h.If(c.User.ID == "", h.P("Sign in to add a trip.")),
)
```

> [!NOTE]
> Go makes both arguments of `h.If` before the call. If a value can be missing, use a normal `if`.

## Your Own Components

A component is a Go function that returns `h.Node`:

```go
func TripCard(t bothy.Row[Trip]) h.Node {
	return h.Article(h.Class("card"), h.Key(t.ID), h.H2(t.Data.Name), h.P(t.Data.Hut))
}
```

Look in [UI Components](ui.md) before you write one.

## Escaping

Bothy escapes all text and all attribute values. It also blocks an unsafe address, such as `javascript:`, in `href` and `src`.

Attributes such as `onclick` and `style` are not permitted. The [content security policy](protections.md#content-security-policy) blocks them in the browser too. Put CSS in `app.Style` and JavaScript in `app.Script`.

`h.Unsafe` sends HTML with no changes.

> [!WARNING]
> Never give `h.Unsafe` text that comes from a user.
