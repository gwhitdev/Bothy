package main

import (
	"bothy"
	"bothy/h"
	"bothy/ui"
)

// Stove is one row of the table stoves.
type Stove struct {
	Name string `max:"200"`
	Fuel string `options:"None|Gas"`
	Size string `options:"100 g|230 g" show:"fuel=Gas"`
}

// StoveID names one stove.
type StoveID struct {
	ID string `max:"40"`
}

// StoveChange is the input of change_stove: the ID and all fields.
type StoveChange struct {
	ID   string `max:"40"`
	Data Stove  `inline:""`
}

// addStoves declares the view stoves: the table, its actions and its pages.
// bothy wrote the first version from this sentence:
//
//	bothy create view stoves with name, fuel as None or Gas, size as "100 g" or "230 g" only when fuel is Gas
func addStoves(app *bothy.App) *bothy.Table[Stove] {
	stoves := bothy.OpenTable[Stove](app, "stoves")

	bothy.Action(app, "add_stove", "Add a stove.", bothy.SignedIn,
		func(c *bothy.Ctx, in Stove) (bothy.Row[Stove], error) {
			r, err := stoves.Add(c, in)
			if err == nil {
				c.Toast("Added “" + r.Data.Name + "”.")
			}
			return r, err
		})
	bothy.Action(app, "change_stove", "Change a stove. Send all fields. An optional field that you leave out becomes empty.", bothy.SignedIn,
		func(c *bothy.Ctx, in StoveChange) (bothy.Row[Stove], error) {
			r, err := stoves.Change(c, in.ID, func(v *Stove) error {
				v.Name = in.Data.Name
				v.Fuel = in.Data.Fuel
				v.Size = in.Data.Size
				return nil
			})
			if err == nil {
				c.Toast("Saved “" + r.Data.Name + "”.")
			}
			return r, err
		})
	bothy.Action(app, "remove_stove", "Remove a stove.", bothy.SignedIn,
		func(c *bothy.Ctx, in StoveID) (bothy.Row[Stove], error) {
			r, err := stoves.Remove(c, in.ID)
			if err == nil {
				c.Toast("Removed “" + r.Data.Name + "”.")
				c.GoTo("/stoves")
			}
			return r, err
		},
		// A program must ask a person first. The sentence names the stove, so the person knows what goes.
		bothy.AskHuman(func(c *bothy.Ctx, in StoveID) string {
			r, ok := stoves.Get(c, in.ID)
			if !ok {
				return "Remove a stove that does not exist now."
			}
			return "Remove the stove “" + r.Data.Name + "”."
		}))

	app.Page("/stoves", "Stoves", bothy.SignedIn, func(c *bothy.Ctx) (h.Node, error) {
		return c.View("stoves.html", stoves.Grid(c, bothy.Grid[Stove]{
			Caption: "Stoves",
			Search:  []string{"name"},
			Sort:    "name",
			Columns: []bothy.Column[Stove]{
				{Title: "Name", Sort: "name", Cell: func(r bothy.Row[Stove]) any { return h.Link(h.Href("/stoves/"+r.ID), r.Data.Name) }},
				{Title: "Fuel", Sort: "fuel", Cell: func(r bothy.Row[Stove]) any { return ui.Badge(ui.Neutral, r.Data.Fuel) }},
				{Title: "Size", Sort: "size", Cell: func(r bothy.Row[Stove]) any { return ui.Badge(ui.Neutral, r.Data.Size) }},
			},
			Empty: ui.Empty("No stoves yet", "Use “Add stove” to make the first one."),
		}))
	})
	app.Page("/stoves/{id}", "Stove", bothy.SignedIn, func(c *bothy.Ctx) (h.Node, error) {
		r, ok := stoves.Get(c, c.Param("id"))
		if !ok {
			return nil, bothy.Fail(404, "This stove does not exist.")
		}
		c.Title(r.Data.Name)
		return c.View("stove.html", r)
	})
	return stoves
}
