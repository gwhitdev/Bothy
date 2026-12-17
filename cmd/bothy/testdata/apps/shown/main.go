// An app with a field that shows only when a different field has a value.
package main

import (
	"bothy"
	"bothy/h"
)

type Trip struct {
	Name   string `max:"80"`
	Leaves string `kind:"date"`
}

func main() {
	app := bothy.New("Basic")
	bothy.AddAccounts(app)
	trips := bothy.Manage[Trip](app, "/trips", "Trips", "trips", bothy.SignedIn)
	app.Menu = []string{"/trips", "/stoves"}
	app.Page("/", "Home", bothy.SignedIn, func(c *bothy.Ctx) (h.Node, error) {
		first, _ := trips.First(c, "1 order by name")
		return h.P(first.Data.Name, " leaves on ", first.Data.Leaves), nil
	})
	app.Templates(views, "views")
	addStoves(app)
	app.Run()
}
