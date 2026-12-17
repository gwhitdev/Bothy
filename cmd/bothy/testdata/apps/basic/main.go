// A small app for the tests of bothy.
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
	app.Menu = []string{"/trips"}
	app.Page("/", "Home", bothy.SignedIn, func(c *bothy.Ctx) (h.Node, error) {
		first, _ := trips.First(c, "1 order by name")
		return h.P(first.Data.Name, " leaves on ", first.Data.Leaves), nil
	})
	app.Run()
}
