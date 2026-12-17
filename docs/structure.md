# Project Structure

- [Introduction](#introduction)
- [A Small App](#a-small-app)
- [A Larger App](#a-larger-app)
- [The Data Folder](#the-data-folder)
- [Static Files](#static-files)

## Introduction

Bothy does not demand a folder structure. Start with one `main.go`. Divide it when it becomes difficult to read.

## A Small App

```txt
myapp/
    main.go
    main_test.go
    data/           made on the first start
```

Keep `data` out of Git. It contains the database and the key for sessions.

## A Larger App

Give each subject its own file, with one function that adds it to the app:

```txt
myapp/
    main.go
    trips.go
    kit.go
    views/          HTML templates
    static/
```

```go
package main

import (
	"bothy"
	"bothy/h"
)

type Trip struct {
	Name string `max:"80"`
}

func addTrips(app *bothy.App) *bothy.Table[Trip] {
	trips := bothy.OpenTable[Trip](app, "trips")
	app.Page("/trips", "Trips", bothy.SignedIn, func(c *bothy.Ctx) (h.Node, error) {
		return h.P(trips.Count(c, "1"), " trips"), nil
	})
	return trips
}

func main() {
	app := bothy.New("Trips")
	bothy.AddAccounts(app)
	addTrips(app)
	app.Run()
}
```

A part that needs the table of another part gets it as an argument. There is no global state and no service container. See [Sharing Services](services.md).

## The Data Folder

| File | Content |
|---|---|
| `app.db` | The SQLite database |
| `app.db-wal`, `app.db-shm` | Work files of SQLite, while the app runs |
| `secret` | The key for sessions |
| `lock` | Stops a second app that uses the same folder |

## Static Files

Put the files in the program with `embed`, so that the deployment stays one file:

```go
package main

import (
	"os"

	"bothy"
)

func main() {
	app := bothy.New("Trips")
	// With embed, use an embed.FS here in place of os.DirFS.
	app.Files("/static/", os.DirFS("static"))
	app.Run()
}
```

Bothy does not show a list of the files in a folder. Everyone can open a static file, so do not put private files there.
