# Actions

- [Introduction](#introduction)
- [Defining Actions](#defining-actions)
- [Showing Forms](#showing-forms)
    - [Form Options](#form-options)
    - [Fixed Values](#fixed-values)
- [Responses](#responses)
- [Transactions](#transactions)
    - [Work After the Commit](#work-after-the-commit)
- [Action Options](#action-options)

## Introduction

An action is one thing that a user can do, such as "add a trip". You declare it one time, and it works for three types of caller:

- a person, with a form
- a script, with the JSON API
- an AI agent, with MCP

## Defining Actions

An action has a name, a description, a policy and a function. The function gets a struct and returns a result.

```go
type NewTrip struct {
	Name   string `max:"80"`
	Leaves string `label:"Leaves on" kind:"date"`
}

func addTripAction() *bothy.Act[NewTrip, bothy.Row[Trip]] {
	return bothy.Action(app, "add_trip", "Add a trip to the plan.", bothy.SignedIn,
		func(c *bothy.Ctx, in NewTrip) (bothy.Row[Trip], error) {
			return trips.Add(c, Trip{Name: in.Name, Leaves: in.Leaves, Status: "Idea"})
		})
}
```

`bothy.Action` returns a handle, `*bothy.Act[In, Out]`. Keep it in a variable to show the action as a form. The name `add_trip` is for the API, MCP and templates. In Go, use the handle.

Write the description for people and for AI agents. An agent uses it to select the correct tool.

The name must look like `add_trip`. The fields of the struct become the form and the [checks](validation.md). A form can also [react](reactive-forms.md) while the user types.

## Showing Forms

`c.Form` shows an action as a form. It takes the handle from `bothy.Action`. If the user is not permitted to do the action, it shows nothing.

```go
addTrip := bothy.Action(app, "add_trip", "Add a trip to the plan.", bothy.SignedIn, addTripFunc)

c.Form(addTrip)
```

If you write the name of the handle incorrectly, the program does not compile. If the handle is `nil`, because the page runs before you assign it, the page stops with a message that has the line of the form.

`c.DialogForm` shows a button that opens the form in a dialog. If the input is not correct, the dialog stays open.

```go
c.DialogForm("Add trip", addTrip)
```

A page can use a handle that you assign after the page, because the page runs only when a request arrives:

```go
var addTrip *bothy.Act[NewTrip, bothy.Row[Trip]]
app.Page("/trips", "Trips", bothy.SignedIn, func(c *bothy.Ctx) (h.Node, error) {
	return c.Form(addTrip), nil
})
addTrip = bothy.Action(app, "add_trip", "Add a trip to the plan.", bothy.SignedIn, addTripFunc)
```

A form for an action with `MachinesOnly()` stops the page with a message. Go cannot find this when it compiles.

### Form Options

```go
c.Form(packItem,
	bothy.Fix("id", id),
	bothy.Button("Pack"),
	bothy.FormClass("second"))
```

| Option | Use |
|---|---|
| `Fix(field, value)` | Set a field and hide it. See [Fixed Values](#fixed-values) |
| `Fill(field, value)` | Set the first value of a field |
| `Choices(field, list)` | Make a field a list |
| `Button(text)` | The text of the button |
| `Say(text)` | A sentence above the button |
| `FormClass(class)` | `inline`, `second` or `danger` |

### Fixed Values

Bothy signs each value from `Fix` for one user and one action. If somebody changes the value in the form, Bothy refuses it.

> [!WARNING]
> The signature protects the form only. A user can still call the action with a different ID, from a script or from the API. Use [owned rows](authorization.md#owned-rows), or add `FormOnly()` to the action.

## Responses

After an action, the person goes back to the page with the form. You can change that:

```go
type Finish struct{ ID string }

func finishAction() {
	bothy.Action(app, "finish_trip", "Mark a trip as complete.", bothy.SignedIn,
		func(c *bothy.Ctx, in Finish) (bothy.Row[Trip], error) {
			trip, err := trips.Change(c, in.ID, func(t *Trip) error {
				t.Status = "Complete"
				return nil
			})
			c.Toast("The trip is complete.")
			c.GoTo("/trips")
			return trip, err
		})
}
```

- `c.Toast` shows a short message.
- `c.GoTo` opens a different page of the app.
- `c.Show` shows a page one time, for a value such as a new password.

A program ignores these three and gets the result as JSON.

## Transactions

All changes in one action are one transaction. If the action returns an error, the database does not change.

### Work After the Commit

Use `c.After` for work that must occur only if the action succeeds, such as an email:

```go
bothy.Action(app, "invite", "Invite the group.", bothy.SignedIn,
	func(c *bothy.Ctx, in struct{}) (string, error) {
		c.After(func() { go fmt.Println("Send the email here") })
		return "Invited", nil
	})
```

The function runs before the response. Start slow work with `go`. That work stops if the app stops.

## Action Options

Put the options after the function:

```go
bothy.Action(app, "count_trips", "Count the trips.", bothy.SignedIn,
	func(c *bothy.Ctx, in struct{}) (int, error) { return trips.Count(c, "1"), nil },
	bothy.ReadOnly(), bothy.Limit(30, time.Minute))
```

| Option | Use |
|---|---|
| `ReadOnly()` | The action cannot change data, and it does not wait for the writer |
| `HumansOnly()` | No API and no MCP tool |
| `FormOnly()` | Only a form that the app showed. No API, no MCP tool and no script |
| `MachinesOnly()` | No form |
| `Limit(n, period)` | The number of calls for each user or address |
| `AskHuman(explain)` | A person must approve each call from a program |

[API and AI Agents](agents.md#human-approval) explains `AskHuman`.
