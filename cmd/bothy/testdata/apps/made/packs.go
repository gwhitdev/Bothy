package main

import "bothy"

// Pack is one row of the table packs.
type Pack struct {
	Name string `max:"200"`
}

// addPacks declares the table packs. bothy wrote the first version from this sentence:
//
//	bothy create section packs with name
func addPacks(app *bothy.App) *bothy.Table[Pack] {
	return bothy.Manage[Pack](app, "/packs", "Packs", "packs", bothy.SignedIn)
}
