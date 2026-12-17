package main

import (
	"fmt"
	"time"

	"bothy"
	"bothy/h"
)

// 1. Data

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

// 2. Handles

type Entries struct {
	Rows   *bothy.Table[Entry]
	Add    *bothy.Act[Entry, bothy.Row[Entry]]
	Remove *bothy.Act[EntryID, bothy.Row[Entry]]
	Sheet  *bothy.Route

	view *bothy.Template
}

// 3. Contents. The templates use the names add_entry and remove_entry. Bothy
// checks them when the app starts.

func addEntries(app *bothy.App) *Entries {
	e := &Entries{Rows: bothy.OpenTable[Entry](app, "entries"), view: app.Template("timesheet.html")}
	e.Add = bothy.Action(app, "add_entry", "Record hours for one day.", bothy.SignedIn, e.add)
	e.Remove = bothy.Action(app, "remove_entry", "Remove one of your entries.", bothy.SignedIn, e.remove, bothy.AskHuman(e.explainRemove))
	e.Sheet = app.Page("/", "Timesheet", bothy.SignedIn, e.sheet)
	return e
}

// 4. Actions

func (e *Entries) add(c *bothy.Ctx, in Entry) (bothy.Row[Entry], error) {
	c.Toast("Saved. The pay is " + in.Pay + ".")
	return e.Rows.Add(c, in)
}

func (e *Entries) remove(c *bothy.Ctx, in EntryID) (bothy.Row[Entry], error) {
	return e.Rows.Remove(c, in.ID)
}

func (e *Entries) explainRemove(c *bothy.Ctx, in EntryID) string {
	row, ok := e.Rows.Get(c, in.ID)
	if !ok {
		return "Remove an entry that does not exist now."
	}
	return fmt.Sprintf("Remove %d minutes on %s.", row.Data.Minutes, row.Data.Day)
}

// 5. Pages

func (e *Entries) sheet(c *bothy.Ctx) (h.Node, error) {
	minutes, _ := bothy.One[int](c, "select coalesce(sum(minutes), 0) from entries where person = :me")
	return e.view.Show(c, map[string]any{
		"Entries": e.Rows.Where(c, "1 order by day desc limit 50"),
		"Total":   fmt.Sprintf("%d h %02d min", minutes/60, minutes%60),
		"Today":   time.Now().Format(time.DateOnly),
	})
}
