// An app that compiles and starts, but breaks a rule of AGENTS.md on each
// marked line. It is for the tests of bothy check.
package main

import (
	"embed"
	"net/http"

	"bothy"
	"bothy/h"
)

//go:embed views
var views embed.FS

type Note struct {
	Person string `owner:"" ref:"accounts cascade" private:""`
	Text   string `max:"200"`
}

type NoteID struct {
	ID string `max:"40"`
}

type login struct {
	Name string `max:"60"`
}

func main() {
	app := bothy.New("Rules")
	bothy.AddAccounts(app)
	app.Templates(views, "views")
	notes := bothy.OpenTable[Note](app, "notes")

	// Rule: an action that removes asks a person first.
	bothy.Action(app, "remove_note", "Remove a note.", bothy.SignedIn,
		func(c *bothy.Ctx, in NoteID) (bothy.Row[Note], error) { return notes.Remove(c, in.ID) })
	// Rule: no call to a different server in an action that changes data.
	bothy.Action(app, "add_note", "Add a note.", bothy.SignedIn,
		func(c *bothy.Ctx, in Note) (bothy.Row[Note], error) {
			http.Get("https://example.com/ping")
			return notes.Add(c, in)
		})
	// Rule: sign-in is for people only, with a limit.
	bothy.Action(app, "log_in", "Start a session.", bothy.Public,
		func(c *bothy.Ctx, in login) (struct{}, error) { return struct{}{}, nil })
	// Correct: the person approves, and the call to a server is after the commit.
	bothy.Action(app, "delete_note", "Delete a note.", bothy.SignedIn,
		func(c *bothy.Ctx, in NoteID) (bothy.Row[Note], error) {
			c.After(func() { http.Get("https://example.com/ping") })
			return notes.Remove(c, in.ID)
		},
		bothy.AskHuman(func(c *bothy.Ctx, in NoteID) string { return "Delete a note." }))

	app.Page("/", "Notes", bothy.SignedIn, func(c *bothy.Ctx) (h.Node, error) {
		// Rule: SQL on a table with an owner uses :me.
		all := bothy.Query[Note](c, "select text from notes")
		mine := bothy.Query[Note](c, "select text from notes where person = :me")
		// Rule: a page does not change data.
		c.Exec("update notes set text = 'seen'")
		// Rule: each repeated element has a key.
		return h.Group(
			h.Each(all, func(n Note) h.Node { return h.P(n.Text) }),
			h.Each(mine, func(n Note) h.Node { return h.P(h.Key(n.Text), n.Text) }),
			// Rule: review each h.Unsafe.
			h.Unsafe("<hr>"),
		), nil
	})
	app.Page("/all", "All notes", bothy.Role("admin"), func(c *bothy.Ctx) (h.Node, error) {
		var n int
		// Review: AllOwners shows the rows of each person.
		c.AllOwners(func() { n = notes.Count(c, "1") })
		return h.P(n), nil
	})
	app.View("/list", "List", bothy.SignedIn, "list.html")
	app.Run()
}
