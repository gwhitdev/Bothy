package main

import (
	"fmt"

	"bothy"
	"bothy/h"
	"bothy/ui"
)

// 1. Data

type Kit struct {
	Item   string `max:"80"`
	Trip   string `ref:"trips cascade"`
	Weight int    `label:"Weight in grams" name:"weight_g" min:"1" max:"30000"`
	Packed bool
}

// KitRef names one item, for the actions that change it.
type KitRef struct {
	ID string `max:"40"`
}

// 2. Handles

type Kits struct {
	Rows    *bothy.Table[Kit]
	Add     *bothy.Act[Kit, bothy.Row[Kit]]
	Pack    *bothy.Act[KitRef, bothy.Row[Kit]]
	Remove  *bothy.Act[KitRef, bothy.Row[Kit]]
	List    *bothy.Route
	ForTrip *bothy.RouteFor[bothy.RowRef]

	trips *bothy.Managed[Trip]
}

// 3. Contents

func addKit(app *bothy.App, trips *bothy.Managed[Trip]) *Kits {
	k := &Kits{Rows: bothy.OpenTable[Kit](app, "kit"), trips: trips}
	k.Add = bothy.Action(app, "add_kit", "Add an item to the kit of a trip.", bothy.SignedIn, k.add)
	k.Pack = bothy.Action(app, "pack_kit", "Mark an item as packed, or as not packed.", bothy.SignedIn, k.pack)
	k.Remove = bothy.Action(app, "remove_kit", "Remove an item from the kit.", bothy.SignedIn, k.remove, bothy.AskHuman(k.explainRemove))
	k.List = app.Page("/kit", "Kit", bothy.SignedIn, k.list)
	k.ForTrip = bothy.PageFor(app, "/trips/{id}/kit", "Kit for a trip", bothy.SignedIn, k.forTrip)
	return k
}

// 4. Actions

func (k *Kits) add(c *bothy.Ctx, in Kit) (bothy.Row[Kit], error) {
	c.Toast(in.Item + " is on the list.")
	return k.Rows.Add(c, in)
}

func (k *Kits) pack(c *bothy.Ctx, in KitRef) (bothy.Row[Kit], error) {
	return k.Rows.Change(c, in.ID, func(item *Kit) error {
		item.Packed = !item.Packed
		return nil
	})
}

func (k *Kits) remove(c *bothy.Ctx, in KitRef) (bothy.Row[Kit], error) {
	return k.Rows.Remove(c, in.ID)
}

func (k *Kits) explainRemove(c *bothy.Ctx, in KitRef) string {
	item, ok := k.Rows.Get(c, in.ID)
	if !ok {
		return "Remove an item that does not exist now."
	}
	return "Remove " + item.Data.Item + " from the kit."
}

// 5. Pages

func (k *Kits) list(c *bothy.Ctx) (h.Node, error) {
	return h.Group(
		ui.Head("Kit", c.DialogForm("Add item", k.Add)),
		k.Rows.Grid(c, bothy.Grid[Kit]{Caption: "Kit", Sort: "item", Search: []string{"item"},
			Columns: []bothy.Column[Kit]{
				{Title: "Item", Sort: "item", Cell: func(r bothy.Row[Kit]) any { return r.Data.Item }},
				{Title: "Trip", Cell: func(r bothy.Row[Kit]) any {
					trip, ok := k.trips.Get(c, r.Data.Trip)
					if !ok {
						return ""
					}
					return k.ForTrip.Link(c, bothy.RowRef{ID: trip.ID}, trip.Data.Name)
				}},
				{Title: "Weight", Sort: "weight_g", Number: true, Cell: func(r bothy.Row[Kit]) any { return grams(r.Data.Weight) }},
				{Title: "Packed", Cell: func(r bothy.Row[Kit]) any { return k.packButton(c, r) }},
			},
			Empty: ui.Empty("No kit yet", "Add the items that you will carry."),
		}),
	), nil
}

func (k *Kits) forTrip(c *bothy.Ctx, p bothy.RowRef) (h.Node, error) {
	trip, ok := k.trips.Get(c, p.ID)
	if !ok {
		return nil, bothy.Fail(404, "This trip does not exist.")
	}
	c.Title("Kit for " + trip.Data.Name)
	items := k.Rows.Where(c, "trip = ? order by packed, item", trip.ID)
	packed := 0
	for _, r := range items {
		if r.Data.Packed {
			packed++
		}
	}
	return h.Group(
		ui.Head("Kit for "+trip.Data.Name,
			c.DialogForm("Add item", k.Add, bothy.Fix("trip", trip.ID)),
			k.trips.Show.Link(c, p, "Open the trip")),
		ui.Progress("Packed", packed, len(items)),
		h.Ul(h.Class("list"), h.Each(items, func(r bothy.Row[Kit]) h.Node {
			return h.Li(h.Key(r.ID), h.Span(h.Class("grow"), r.Data.Item, h.Br(), h.Small(grams(r.Data.Weight))),
				k.packButton(c, r),
				c.DialogForm("Remove", k.Remove, bothy.Fix("id", r.ID), bothy.FormClass("danger"),
					bothy.Say("Remove "+r.Data.Item+" from the kit?")))
		})),
	), nil
}

// packButton is the form that changes Packed for one item.
func (k *Kits) packButton(c *bothy.Ctx, r bothy.Row[Kit]) h.Node {
	text := "Pack"
	if r.Data.Packed {
		text = "Unpack"
	}
	return c.Form(k.Pack, bothy.Fix("id", r.ID), bothy.Button(text), bothy.FormClass("inline"))
}

func grams(g int) string { return fmt.Sprintf("%.1f kg", float64(g)/1000) }
