// An app with its own sign-in: it sets Users, and has no accounts.
package main

import "bothy"

func main() {
	app := bothy.New("Custom")
	app.Users = func(id string) (bothy.User, bool) {
		return bothy.User{ID: id, Session: "fixed"}, id == "owner"
	}
	app.Run()
}
