# Installation

- [Meet Bothy](#meet-bothy)
    - [Is Bothy a Good Choice?](#is-bothy-a-good-choice)
- [Requirements](#requirements)
- [Your First App](#your-first-app)
- [An App in Its Own Folder](#an-app-in-its-own-folder)
- [Next Steps](#next-steps)

## Meet Bothy

Bothy is a web framework in Go. You declare what a user can do one time. Bothy makes the form, the checks, the JSON API and the tool for AI agents.

It includes SQLite, accessible UI components and live pages. You do not install a database, a cache, a JavaScript build or other Go packages.

### Is Bothy a Good Choice?

Bothy is good for internal tools, admin apps and small products that run on one server. Use a different framework if you need many servers that write to one database, or a large JavaScript application in the browser.

## Requirements

- Go 1.24 or later
- a C compiler, such as `gcc` or `clang`, because the build compiles SQLite

On Ubuntu or Debian, install the compiler with `sudo apt install build-essential`. On a Mac, run `xcode-select --install`.

## Your First App

Get the code, and make a folder for your app:

```sh
git clone https://github.com/gwhitdev/Bothy
cd Bothy
mkdir -p examples/myapp
```

Put this in `examples/myapp/main.go`:

```go
package main

import (
	"bothy"
	"bothy/h"
)

type Note struct {
	Text string `max:"200"`
}

func main() {
	app := bothy.New("My App")
	notes := bothy.OpenTable[Note](app, "notes")

	addNote := bothy.Action(app, "add_note", "Add a note.", bothy.Public,
		func(c *bothy.Ctx, in Note) (bothy.Row[Note], error) {
			return notes.Add(c, in)
		})

	app.Page("/", "Notes", bothy.Public, func(c *bothy.Ctx) (h.Node, error) {
		return h.Group(
			h.H1("Notes"),
			h.Ul(h.Each(notes.All(c), func(n bothy.Row[Note]) h.Node {
				return h.Li(h.Key(n.ID), n.Data.Text)
			})),
			c.Form(addNote),
		), nil
	})

	app.Run()
}
```

Start it:

```sh
go run ./examples/myapp
```

The first build compiles SQLite, so it can take 30 seconds or more. Later builds are fast. Open <http://127.0.0.1:8080> in two windows and add a note. It shows in both.

## An App in Its Own Folder

The module name is `bothy`, so `go get` cannot find it yet. Point your own module at your copy of the code:

```sh
mkdir myapp && cd myapp
go mod init myapp
go mod edit -require bothy@v0.0.0 -replace bothy=../Bothy
```

## Next Steps

- [Request Lifecycle](lifecycle.md) explains how the parts work together.
- [Actions](actions.md) is the most important page in this documentation.
- [Managed Sections](manage.md) shows how one struct makes a full section of an app.

The repository also has four examples: `trips`, `timesheet`, `gallery` and `notes`. AI coding agents can read `AGENTS.md`.
