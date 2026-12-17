package main

import (
	"fmt"
	"time"

	"bothy"
	"bothy/h"
	"bothy/ui"
)

// The overview uses trips and kit, so it has its own file. Kit needs trips,
// and the overview needs both. Each dependency goes one way.

func addOverview(app *bothy.App, trips *bothy.Managed[Trip], kit *Kits) *bothy.Route {
	o := &overview{trips: trips, kit: kit}
	return app.Page("/", "Overview", bothy.SignedIn, o.page)
}

type overview struct {
	trips *bothy.Managed[Trip]
	kit   *Kits
}

// load is the kit of one trip.
type load struct {
	ID     string
	Trip   string
	Grams  int
	Items  int
	Packed int
}

func (o *overview) page(c *bothy.Ctx) (h.Node, error) {
	loads := bothy.Query[load](c, `
		select t.id as id, t.name as trip, sum(k.weight_g) as grams, count(*) as items, sum(k.packed) as packed
		from kit k join trips t on t.id = k.trip
		group by t.id order by grams desc limit 8`)
	next, planned := o.trips.First(c, "leaves >= ? order by leaves limit 1", time.Now().Format(time.DateOnly))
	total := o.kit.Rows.Count(c, "1")
	if total == 0 && !planned {
		return h.Group(ui.Head("Overview"), ui.Empty("No trips yet", "Add a trip, then add the kit that you will carry.",
			ui.LinkButton(o.trips.List.Href(), "Go to trips"))), nil
	}
	var when h.Node = h.P("No date")
	if planned {
		when = h.P(o.trips.Show.Link(c, bothy.RowRef{ID: next.ID}, next.Data.Name), ", ", next.Data.Leaves)
	}
	return h.Group(
		ui.Head("Overview"),
		ui.Stats(
			ui.Stat{Name: "Trips", Value: fmt.Sprint(o.trips.Count(c, "status <> 'Complete'")), Note: "not complete"},
			ui.Stat{Name: "Kit", Value: fmt.Sprint(total), Note: fmt.Sprintf("%d packed", o.kit.Rows.Count(c, "packed"))},
		),
		ui.Columns(
			ui.Card("Next trip", when, h.Each(loads, func(l load) h.Node {
				return h.Div(h.Key(l.ID), ui.Progress(l.Trip, l.Packed, l.Items),
					o.kit.ForTrip.Link(c, bothy.RowRef{ID: l.ID}, "Kit for "+l.Trip))
			})),
			ui.Card("", c.Later("weights", func() h.Node {
				var bars []ui.Bar
				for _, l := range loads {
					bars = append(bars, ui.Bar{Name: l.Trip, Value: float64(l.Grams), Text: grams(l.Grams)})
				}
				return ui.Bars("Weight for each trip", bars...)
			})),
		),
	), nil
}
