# Validation

- [Introduction](#introduction)
- [Writing Rules](#writing-rules)
- [Available Types](#available-types)
    - [Kinds of Text](#kinds-of-text)
- [Available Tags](#available-tags)
- [Rules in Code](#rules-in-code)
- [Unique Values](#unique-values)
- [Error Format](#error-format)

## Introduction

Bothy checks the input before your function runs. The rules are tags on the fields of the input struct. A form, the API and an AI agent all get the same rules and the same messages.

## Writing Rules

```go
type Booking struct {
	Guest  string `max:"60" help:"The name on the booking."`
	Email  string `kind:"email"`
	Nights int    `min:"1" max:"14"`
	Room   string `options:"Bunk room|Family room"`
	Arrive string `label:"Arrival" kind:"date"`
	Note   string `kind:"long" optional:""`
	Dog    bool   `label:"We bring a dog"`
}
```

Each field is necessary, unless it has `optional:""`. A `bool` is always optional.

## Available Types

A field can be a `string`, `bool`, `int`, `int64` or `float64`.

### Kinds of Text

| Kind | Input | Check |
|---|---|---|
| `text` | One line. This is the default | No line breaks |
| `long` | More than one line | |
| `email` | Email address | Correct form |
| `url` | Web address | Starts with `https://` or `http://` |
| `date` | Date | A true date, as `2026-12-31` |
| `secret` | Password | The form never shows it again |

## Available Tags

| Tag | Use |
|---|---|
| `label` | The label. The default comes from the field name |
| `help` | A sentence below the field |
| `name` | The name in JSON and in the database |
| `optional` | The field can be empty |
| `min`, `max` | The limits of a number, or the number of characters |
| `options` | The permitted values, with a vertical line between them |
| `pattern` | A regular expression for the full text |
| `kind` | The kind of text |
| `show` | The condition for the field. See [Reactive Forms](reactive-forms.md#showing-fields) |
| `computed` | The app calculates the field. See [Reactive Forms](reactive-forms.md#calculating-values) |

Text without `max` can have 1,000 characters. Bothy removes the spaces at the start and the end, except in a `secret`.

If you write a tag name incorrectly, such as `optoinal`, the app does not start.

## Rules in Code

For a rule that needs data, return `bothy.FieldError`. The message shows beside the field.

```go
type Plan struct {
	Name   string
	Leaves string `kind:"date"`
}

func planAction() {
	bothy.Action(app, "plan_trip", "Plan a trip.", bothy.SignedIn,
		func(c *bothy.Ctx, in Plan) (bothy.Row[Trip], error) {
			if in.Leaves < time.Now().Format(time.DateOnly) {
				return bothy.Row[Trip]{}, bothy.FieldError("leaves", "Use a date in the future.")
			}
			return trips.Add(c, Trip{Name: in.Name, Leaves: in.Leaves})
		})
}
```

## Unique Values

Do not write a check for a value that must be different in each row. Put `unique` on the field of the [table](tables.md#unique-values). Bothy shows "This value is in use." beside the field with the same name.

## Error Format

The API returns the status 422:

```json
{
  "error": {
    "status": 422,
    "message": "Correct the input.",
    "fields": { "nights": "Use 14 or less." }
  }
}
```

An unknown field is also an error. Thus a spelling mistake in a script does not stay hidden.
