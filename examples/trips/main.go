// Trips: plan group trips to mountain huts. It shows the shape of a larger
// app: main.go is the map, and each subject has its own file.
//
//	main.go      the app, the subjects in order, the menu
//	kit.go       one subject with its own actions and pages
//	overview.go  a page that uses more than one subject
package main

import "bothy"

// Trip needs no code of its own, so Manage makes its section.
type Trip struct {
	Name   string `max:"80" unique:"nocase"`
	Hut    string `max:"80"`
	Leaves string `label:"Leaves on" kind:"date"`
	Status string `options:"Idea|Booked|Complete"`
	Notes  string `kind:"long" optional:"" max:"2000"`
}

func main() {
	app := bothy.New("Trips")
	bothy.AddAccounts(app)

	trips := bothy.Manage[Trip](app, "/trips", "Trips", "trips", bothy.SignedIn)
	kit := addKit(app, trips)
	home := addOverview(app, trips, kit)

	app.Menu(home, trips.List, kit.List)
	app.Run()
}
