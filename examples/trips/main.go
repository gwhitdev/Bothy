// Trips: plan group trips to mountain huts. Two structs make most of the app.
package main

import (
	"fmt"
	"time"

	"bothy"
	"bothy/h"
	"bothy/ui"
)

type Trip struct {
	Name   string `max:"80" unique:"nocase"`
	Hut    string `max:"80"`
	Leaves string `label:"Leaves on" kind:"date"`
	Status string `options:"Idea|Booked|Complete"`
	Notes  string `kind:"long" optional:"" max:"2000"`
}

type Kit struct {
	Item   string `max:"80"`
	Trip   string `ref:"trips cascade"`
	Weight int    `label:"Weight in grams" name:"weight_g" min:"1" max:"30000"`
	Packed bool
}

func main() {
	app := bothy.New("Trips")
	bothy.AddAccounts(app)
	trips := bothy.Manage[Trip](app, "/trips", "Trips", "trips", bothy.SignedIn)
	kit := bothy.Manage[Kit](app, "/kit", "Kit", "kit", bothy.SignedIn)

	home := app.Page("/", "Overview", bothy.SignedIn, func(c *bothy.Ctx) (h.Node, error) {
		type load struct {
			Trip   string
			Grams  int
			Items  int
			Packed int
		}
		loads := bothy.Query[load](c, `
			select t.name as trip, sum(k.weight_g) as grams, count(*) as items, sum(k.packed) as packed
			from kit k join trips t on t.id = k.trip
			group by t.id order by grams desc limit 8`)
		next, planned := trips.First(c, "leaves >= ? order by leaves limit 1", time.Now().Format(time.DateOnly))
		total := kit.Count(c, "1")
		if total == 0 && !planned {
			return h.Group(ui.Head("Overview"), ui.Empty("No trips yet", "Add a trip, then add the kit that you will carry.",
				ui.LinkButton(trips.List.Href(), "Go to trips"))), nil
		}
		var when h.Node = h.P("No date")
		if planned {
			when = h.P(trips.Show.Link(c, bothy.RowRef{ID: next.ID}, next.Data.Name), ", ", next.Data.Leaves)
		}
		return h.Group(
			ui.Head("Overview"),
			ui.Stats(
				ui.Stat{Name: "Trips", Value: fmt.Sprint(trips.Count(c, "status <> 'Complete'")), Note: "not complete"},
				ui.Stat{Name: "Kit", Value: fmt.Sprint(total), Note: fmt.Sprintf("%d packed", kit.Count(c, "packed"))},
			),
			ui.Columns(
				ui.Card("Next trip", when, h.Each(loads, func(l load) h.Node { return ui.Progress(l.Trip, l.Packed, l.Items) })),
				ui.Card("", c.Later("weights", func() h.Node {
					var bars []ui.Bar
					for _, l := range loads {
						bars = append(bars, ui.Bar{Name: l.Trip, Value: float64(l.Grams), Text: fmt.Sprintf("%.1f kg", float64(l.Grams)/1000)})
					}
					return ui.Bars("Weight for each trip", bars...)
				})),
			),
		), nil
	})
	app.Menu(home, trips.List, kit.List)
	app.Run()
}
