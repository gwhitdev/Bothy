// An app where bothy made a part of each kind, for the tests of remove.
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
	app.Menu = []string{"/trips", "/kits", "/packs", "/about"}
	app.Page("/", "Home", bothy.SignedIn, func(c *bothy.Ctx) (h.Node, error) {
		first, _ := trips.First(c, "1 order by name")
		return h.P(first.Data.Name, " leaves on ", first.Data.Leaves), nil
	})
	app.Templates(views, "views")
	addKits(app)
	addPacks(app)
	addPageAbout(app)
	addArchiveTrip(app)
	addJobOldIdeas(app)
	addLogs(app)
	app.Run()
}

// lastArchive is code that a person wrote. It uses the input of archive_trip.
func lastArchive() ArchiveTrip { return ArchiveTrip{} }
