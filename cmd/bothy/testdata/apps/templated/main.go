// An app that already has templates, in the folder pages.
package main

import (
	"embed"

	"bothy"
)

//go:embed pages
var files embed.FS

func main() {
	app := bothy.New("Templated")
	bothy.AddAccounts(app)
	app.Templates(files, "pages")
	app.View("/", "Home", bothy.SignedIn, "home.html")
	app.Menu = []string{"/"}
	app.Run()
}
