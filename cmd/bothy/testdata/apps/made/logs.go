package main

import "bothy"

// Log is one row of the table logs.
type Log struct {
	Text string `max:"200"`
	Pack string `optional:"" ref:"packs"`
}

// addLogs declares the table logs. bothy wrote the first version from this sentence:
//
//	bothy create table logs with text, pack as link to packs optional
func addLogs(app *bothy.App) *bothy.Table[Log] {
	return bothy.OpenTable[Log](app, "logs")
}
