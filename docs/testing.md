# Testing

- [Introduction](#introduction)
- [Preparing the App](#preparing-the-app)
- [Writing Tests](#writing-tests)
- [Testing as a User](#testing-as-a-user)
- [Testing Forms](#testing-forms)
- [What to Test](#what-to-test)

## Introduction

Use the normal `go test`. A Bothy app is an `http.Handler`, so a test can start the full app with a real database. You do not need a fake database.

## Preparing the App

Move your declarations from `main` to a function. A test can then call the same function:

```go
package main

import (
	"bothy"
	"bothy/h"
)

type Note struct {
	Text string `max:"200"`
}

func setup(app *bothy.App) *bothy.Table[Note] {
	notes := bothy.OpenTable[Note](app, "notes")
	bothy.Action(app, "add_note", "Add a note.", bothy.Public,
		func(c *bothy.Ctx, in Note) (bothy.Row[Note], error) { return notes.Add(c, in) })
	app.Page("/", "Notes", bothy.Public, func(c *bothy.Ctx) (h.Node, error) {
		return h.Each(notes.All(c), func(n bothy.Row[Note]) h.Node { return h.P(n.Data.Text) }), nil
	})
	return notes
}

func main() {
	app := bothy.New("Notes")
	setup(app)
	app.Run()
}
```

## Writing Tests

```go
package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bothy"
)

func TestAddNote(t *testing.T) {
	app := bothy.NewWith(bothy.Config{Name: "Test", DataDir: t.TempDir()})
	defer app.Close()
	notes := setup(app)
	server := httptest.NewServer(app.Handler())
	defer server.Close()

	res, err := http.Post(server.URL+"/api/add_note", "application/json", strings.NewReader(`{"text": "Hello"}`))
	if err != nil || res.StatusCode != 200 {
		t.Fatal(res, err)
	}
	if notes.Count(nil, "text = ?", "Hello") != 1 {
		t.Error("the note is not in the table")
	}

	res, err = http.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(res.Body)
	if !strings.Contains(string(page), "Hello") {
		t.Error("the note is not on the page")
	}
}
```

Each test has its own folder, so the tests do not share data.

## Testing as a User

Set `Tokens` in the test, and send the token:

```go
app.Tokens = func(token string) (bothy.User, bool) {
	return bothy.User{ID: token, Roles: []string{"admin"}}, token == "isla"
}
```

Add the header `Authorization: Bearer isla` to the request. Test that a user without the role gets the status 403.

## Testing Forms

A form has a [signature](actions.md#fixed-values), so a test cannot send a form without it. Test the action with the API, which runs the same checks and the same function. Get the page to test its content.

An action with `FormOnly()` has no API. Put its work in a Go function, and test that function.

## What to Test

1. A user cannot change the row of a different user.
2. An action that fails changes nothing.
3. Your own rules, at the limit and one step after it.

You do not need to test the tags. Bothy has tests for them.
