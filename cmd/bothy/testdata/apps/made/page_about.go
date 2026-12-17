package main

import (
	"bothy"
	"bothy/h"
	"bothy/ui"
)

// addPageAbout declares the page /about. bothy wrote the first version from this sentence:
//
//	bothy create page /about called About for everyone
func addPageAbout(app *bothy.App) {
	app.Page("/about", "About", bothy.Public, func(c *bothy.Ctx) (h.Node, error) {
		return h.Group(
			ui.Head("About"),
			h.P("Write the content of this page."),
		), nil
	})
}
