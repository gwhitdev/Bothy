package main

import (
	"bothy"
	"bothy/h"
	"bothy/ui"
)

// Kit is one row of the table kits.
type Kit struct {
	Person string `owner:"" ref:"accounts cascade" private:""`
	Name   string `max:"200"`
	Notes  string `kind:"long" max:"5000" optional:""`
	Trip   string `optional:"" ref:"trips"`
}

// KitID names one kit.
type KitID struct {
	ID string `max:"40"`
}

// KitChange is the input of change_kit: the ID and all fields.
type KitChange struct {
	ID   string `max:"40"`
	Data Kit    `inline:""`
}

// addKits declares the view kits: the table, its actions and its pages.
// bothy wrote the first version from this sentence:
//
//	bothy create view kits with name, notes as long text optional, trip as link to trips optional owned by each person
func addKits(app *bothy.App) *bothy.Table[Kit] {
	kits := bothy.OpenTable[Kit](app, "kits")

	bothy.Action(app, "add_kit", "Add a kit.", bothy.SignedIn,
		func(c *bothy.Ctx, in Kit) (bothy.Row[Kit], error) {
			r, err := kits.Add(c, in)
			if err == nil {
				c.Toast("Added “" + r.Data.Name + "”.")
			}
			return r, err
		})
	bothy.Action(app, "change_kit", "Change a kit. Send all fields. An optional field that you leave out becomes empty.", bothy.SignedIn,
		func(c *bothy.Ctx, in KitChange) (bothy.Row[Kit], error) {
			r, err := kits.Change(c, in.ID, func(v *Kit) error {
				v.Name = in.Data.Name
				v.Notes = in.Data.Notes
				v.Trip = in.Data.Trip
				return nil
			})
			if err == nil {
				c.Toast("Saved “" + r.Data.Name + "”.")
			}
			return r, err
		})
	bothy.Action(app, "remove_kit", "Remove a kit.", bothy.SignedIn,
		func(c *bothy.Ctx, in KitID) (bothy.Row[Kit], error) {
			r, err := kits.Remove(c, in.ID)
			if err == nil {
				c.Toast("Removed “" + r.Data.Name + "”.")
				c.GoTo("/kits")
			}
			return r, err
		},
		// A program must ask a person first. The sentence names the kit, so the person knows what goes.
		bothy.AskHuman(func(c *bothy.Ctx, in KitID) string {
			r, ok := kits.Get(c, in.ID)
			if !ok {
				return "Remove a kit that does not exist now."
			}
			return "Remove the kit “" + r.Data.Name + "”."
		}))

	app.Page("/kits", "Kits", bothy.SignedIn, func(c *bothy.Ctx) (h.Node, error) {
		return c.View("kits.html", kits.Grid(c, bothy.Grid[Kit]{
			Caption: "Kits",
			Search:  []string{"name", "notes"},
			Sort:    "name",
			Columns: []bothy.Column[Kit]{
				{Title: "Name", Sort: "name", Cell: func(r bothy.Row[Kit]) any { return h.Link(h.Href("/kits/"+r.ID), r.Data.Name) }},
			},
			Empty: ui.Empty("No kits yet", "Use “Add kit” to make the first one."),
		}))
	})
	app.Page("/kits/{id}", "Kit", bothy.SignedIn, func(c *bothy.Ctx) (h.Node, error) {
		r, ok := kits.Get(c, c.Param("id"))
		if !ok {
			return nil, bothy.Fail(404, "This kit does not exist.")
		}
		c.Title(r.Data.Name)
		return c.View("kit.html", r)
	})
	return kits
}
