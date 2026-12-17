// Gallery: each part of the ui package on one page.
package main

import (
	"fmt"
	"time"

	"bothy"
	"bothy/h"
	"bothy/ui"
)

type Booking struct {
	Guest  string `max:"60" help:"The name on the booking."`
	Email  string `kind:"email"`
	Nights int    `min:"1" max:"14"`
	Region string `options:"Snowdonia|Cairngorms"`
	Hut    string `help:"The list depends on the region."`
	Arrive string `kind:"date" label:"Arrival"`
	Note   string `kind:"long" optional:""`
	Dog    bool   `label:"We bring a dog"`
	Breed  string `label:"Breed of the dog" show:"dog=true" max:"40"`
	Price  string `computed:""`
}

var huts = map[string][]string{"Snowdonia": {"Dulyn", "Cae Amos"}, "Cairngorms": {"Corrour", "Hutchison"}}

// React runs while the guest types, and again on save.
func (b *Booking) React(c *bothy.Ctx, f *bothy.Fields) {
	var list []bothy.Choice
	for _, n := range huts[b.Region] {
		list = append(list, bothy.Choice{Value: n, Label: n})
	}
	f.Options("hut", list)
	price := 12 * b.Nights
	if b.Dog {
		price += 5
	}
	b.Price = fmt.Sprintf("£%d", price)
}

func main() {
	app := bothy.New("Gallery")
	book := bothy.Action(app, "book", "Book a room.", bothy.Public, func(c *bothy.Ctx, in Booking) (Booking, error) {
		c.Toast("Booked for " + in.Guest + ". The price is " + in.Price + ".")
		return in, nil
	})
	app.Page("/", "Gallery", bothy.Public, func(c *bothy.Ctx) (h.Node, error) {
		return h.Group(
			ui.Crumbs(ui.Crumb{Href: "/", Text: "Bothy"}, ui.Crumb{Text: "Gallery"}),
			ui.Head("Gallery", c.DialogForm("Book a room", book, bothy.Button("Book")),
				ui.Menu("more", "More", h.Link(h.Href("#forms"), "Forms"), h.Link(h.Href("#lists"), "Lists"))),
			ui.Stats(ui.Stat{Name: "Guests tonight", Value: "14", Note: "of 18 beds"}, ui.Stat{Name: "Firewood", Value: "3 days"}, ui.Stat{Name: "Snow", Value: "22 cm", Note: "at the door"}),
			ui.Alert(ui.Info, "The path is open", h.P("The bridge repair is complete.")),
			ui.Alert(ui.Good, "Booking confirmed", h.P("Bunk room, two nights.")),
			ui.Alert(ui.Warn, "Strong wind on Friday", h.P("Look at the forecast before you leave.")),
			ui.Alert(ui.Bad, "The stove does not work", h.P("Bring a gas stove until we repair it.")),
			ui.Columns(
				ui.Card("Badges", ui.Row(ui.Badge(ui.Neutral, "Draft"), ui.Badge(ui.Info, "New"), ui.Badge(ui.Good, "Paid"), ui.Badge(ui.Warn, "Late"), ui.Badge(ui.Bad, "Cancelled"))),
				ui.Card("Person", ui.Row(ui.Avatar("Isla Ross"), h.Span("Isla Ross"), ui.Help("who", "Isla Ross", "Isla keeps the hut from April to October."))),
				ui.Card("Progress", ui.Progress("Roof repair", 7, 10)),
				ui.Card("", ui.Bars("Guests by month", ui.Bar{Name: "May", Value: 41}, ui.Bar{Name: "June", Value: 86}, ui.Bar{Name: "July", Value: 124})),
			),
			h.Section(h.ID("forms"), ui.Card("Form", c.Form(book, bothy.Button("Book")))),
			h.Section(h.ID("lists"), ui.Tabs("info", "About the hut",
				ui.Tab{Title: "Facts", Body: ui.Facts(ui.Pair{Name: "Height", Value: "640 m"}, ui.Pair{Name: "Water", Value: "Stream, 50 m east"}, ui.Pair{Name: "Page made", Value: ui.Time(time.Now())})},
				ui.Tab{Title: "Rules", Body: ui.Accordion(ui.Fold{Title: "Fires", Body: h.P("Use only dead wood."), Open: true}, ui.Fold{Title: "Waste", Body: h.P("Carry all of it out.")})},
				ui.Tab{Title: "Route", Body: h.P("Follow the river for 6 km.")})),
			ui.Empty("No messages", "Messages from guests show here.", ui.LinkButton("/", "Refresh")),
			h.H2("Loading"), ui.Skeleton(3),
		), nil
	})
	app.Run()
}
