// Timesheet: each person records their own hours. It shows owned rows, a form
// that reacts, and HTML templates. entries.go has the one subject.
package main

import (
	"embed"
	"os"

	"bothy"
)

//go:embed views
var views embed.FS

func main() {
	app := bothy.New("Timesheet")
	bothy.AddAccounts(app)
	// With BOTHY_DEV=1, read the templates from the disk for each page.
	if os.Getenv("BOTHY_DEV") == "1" {
		app.Templates(os.DirFS("examples/timesheet"), "views")
	} else {
		app.Templates(views, "views")
	}

	entries := addEntries(app)

	app.Menu(entries.Sheet)
	app.Run()
}
