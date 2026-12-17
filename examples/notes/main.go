// Notes: the smallest useful app.
package main

import (
	"bothy"
	"bothy/h"
)

type Note struct {
	Text string `label:"Your note" max:"200"`
}

func main() {
	app := bothy.New("Notes")
	notes := bothy.OpenTable[Note](app, "notes")

	addNote := bothy.Action(app, "add_note", "Add a note to the board.", bothy.Public,
		func(c *bothy.Ctx, in Note) (bothy.Row[Note], error) {
			return notes.Add(c, in)
		})

	app.Page("/", "Notes", bothy.Public, func(c *bothy.Ctx) (h.Node, error) {
		return h.Group(
			h.H1("Notes"),
			h.Ul(h.Class("list"), h.Each(notes.All(c), func(n bothy.Row[Note]) h.Node {
				return h.Li(h.Key(n.ID), n.Data.Text)
			})),
			c.Form(addNote),
		), nil
	})
	app.Run()
}
