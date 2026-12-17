// An app that compiles, but Bothy stops it at the start: the field size
// shows only when a field that does not exist has a value.
package main

import "bothy"

type Thing struct {
	Name string `max:"80"`
	Size string `options:"S|L" show:"nothing=A"`
}

func main() {
	app := bothy.New("Broken")
	bothy.Manage[Thing](app, "/things", "Things", "things", bothy.SignedIn)
	app.Run()
}
