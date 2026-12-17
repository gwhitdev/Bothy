# Sharing Services

- [Introduction](#introduction)
- [Passing a Service](#passing-a-service)
- [Many Services](#many-services)
- [Values for One Request](#values-for-one-request)
- [Testing with a False Service](#testing-with-a-false-service)
- [Why There Is No Container](#why-there-is-no-container)

## Introduction

A service is an object that more than one part of the app uses, such as a mailer or a client for a payment company. Make it one time in `main`, and pass it to the code that needs it.

This is dependency injection. Bothy does it with normal Go arguments. There is no service container.

## Passing a Service

Write a small interface that has only the functions that you use. Then take it as an argument:

```go
package main

import (
	"log"

	"bothy"
)

type Mailer interface {
	Send(to, text string) error
}

type Invite struct {
	Email string `kind:"email"`
}

func addInvites(app *bothy.App, mail Mailer) {
	bothy.Action(app, "invite", "Invite a person.", bothy.SignedIn,
		func(c *bothy.Ctx, in Invite) (string, error) {
			c.After(func() {
				go func() {
					if err := mail.Send(in.Email, "You have an invitation."); err != nil {
						log.Print("invite: ", err)
					}
				}()
			})
			return "Invited", nil
		})
}

// logMailer writes the message to the log. Use it while you develop.
type logMailer struct{}

func (logMailer) Send(to, text string) error {
	log.Print("mail to ", to, ": ", text)
	return nil
}

func main() {
	app := bothy.New("Trips")
	bothy.AddAccounts(app)
	addInvites(app, logMailer{})
	app.Run()
}
```

The action can use `mail` because Go functions remember the variables around them. If you forget the argument, the program does not compile.

## Many Services

If a function needs more than five or six arguments, put the services in a struct:

```go
type Mailer interface {
	Send(to, text string) error
}

type Services struct {
	Trips *bothy.Table[Trip]
	Kit   *bothy.Table[Kit]
	Mail  Mailer
}

func addReports(app *bothy.App, s Services) {
	app.Page("/report", "Report", bothy.SignedIn, func(c *bothy.Ctx) (h.Node, error) {
		return h.P(s.Trips.Count(c, "1"), " trips, ", s.Kit.Count(c, "1"), " items"), nil
	})
}
```

Go does not tell you about an empty field in a struct, as it does for a missing argument. Thus use arguments while the list is short.

## Values for One Request

Do not put the user or the request in a service. One service serves all requests at the same time, so it would mix the users. Pass `c` to the function that needs it:

```go
func nextTrip(c *bothy.Ctx) (bothy.Row[Trip], bool) {
	return trips.First(c, "status = ? order by leaves", "Booked")
}
```

> [!WARNING]
> Many requests use a service at the same time. If it changes its own data, protect the data with a `sync.Mutex`.

## Testing with a False Service

Pass a different value in a test. You need no library for this.

```go
type testMailer struct {
	sent chan string
}

func (m testMailer) Send(to, text string) error {
	m.sent <- to
	return nil
}
```

Give `testMailer{sent: make(chan string, 1)}` to `addInvites`. Call the action with the [API](testing.md#testing-as-a-user), then read the address from `sent`.

## Why There Is No Container

A container makes objects and finds the correct one for each constructor. This helps in a framework that makes your controllers for you, and where each request builds the app again. In Bothy, `main` runs one time and you call your own functions.

| A container gives | In Bothy |
|---|---|
| One shared object | A variable in `main` |
| A different service in a test | A different argument |
| An object for each request | `c` |
| Objects that need other objects | Make them in order in `main` |

The cost is some lines in `main`. The advantage is that you can read in one place what the app uses, and the compiler finds a missing part. See the [principles](principles.md#9-use-what-people-know).
