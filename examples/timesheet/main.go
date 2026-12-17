// Timesheet: each person records their own hours. It shows owned rows, a form
// that reacts, and HTML templates.
package main

import (
	"embed"
	"fmt"
	"os"
	"time"

	"bothy"
	"bothy/h"
)

//go:embed views
var views embed.FS

type Entry struct {
	Person  string `owner:"" ref:"accounts cascade" private:""`
	Day     string `kind:"date"`
	Work    string `options:"Office|On site"`
	Place   string `show:"work=On site" max:"80"`
	Minutes int    `min:"5" max:"1440"`
	Rate    int    `label:"Pounds for each hour" min:"1" max:"500"`
	Pay     string `computed:""`
}

// React runs while the person types, and again on save.
func (e *Entry) React() {
	pence := e.Minutes * e.Rate * 100 / 60
	e.Pay = fmt.Sprintf("£%d.%02d", pence/100, pence%100)
}

type EntryID struct {
	ID string `max:"40"`
}

func main() {
	app := bothy.New("Timesheet")
	bothy.AddAccounts(app)
	// With BOTHY_DEV=1, read the templates from the disk for each page.
	if os.Getenv("BOTHY_DEV") == "1" {
		app.Templates(os.DirFS("examples/timesheet"), "views")
	} else {
		app.Templates(views, "views")
	}
	entries := bothy.OpenTable[Entry](app, "entries")
	sheet := app.Template("timesheet.html")

	bothy.Action(app, "add_entry", "Record hours for one day.", bothy.SignedIn,
		func(c *bothy.Ctx, in Entry) (bothy.Row[Entry], error) {
			c.Toast("Saved. The pay is " + in.Pay + ".")
			return entries.Add(c, in)
		})
	bothy.Action(app, "remove_entry", "Remove one of your entries.", bothy.SignedIn,
		func(c *bothy.Ctx, in EntryID) (bothy.Row[Entry], error) { return entries.Remove(c, in.ID) },
		bothy.AskHuman(func(c *bothy.Ctx, in EntryID) string {
			e, ok := entries.Get(c, in.ID)
			if !ok {
				return "Remove an entry that does not exist now."
			}
			return fmt.Sprintf("Remove %d minutes on %s.", e.Data.Minutes, e.Data.Day)
		}))

	home := app.Page("/", "Timesheet", bothy.SignedIn, func(c *bothy.Ctx) (h.Node, error) {
		minutes, _ := bothy.One[int](c, "select coalesce(sum(minutes), 0) from entries where person = :me")
		return sheet.Show(c, map[string]any{
			"Entries": entries.Where(c, "1 order by day desc limit 50"),
			"Total":   fmt.Sprintf("%d h %02d min", minutes/60, minutes%60),
			"Today":   time.Now().Format(time.DateOnly),
		})
	})
	app.Menu(home)
	app.Run()
}
