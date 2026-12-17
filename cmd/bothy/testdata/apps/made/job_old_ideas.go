package main

import (
	"time"

	"bothy"
)

// addJobOldIdeas declares the job "old ideas". bothy wrote the first version from this sentence:
//
//	bothy create job "old ideas" every hour
func addJobOldIdeas(app *bothy.App) {
	app.Every(time.Hour, "old ideas", func(c *bothy.Ctx) error {
		// Write the work here. The job runs when the app starts, then after each
		// period. A run is one transaction: if it returns an error, its changes go
		// back. Call a different server before the first use of the database.
		return nil
	})
}
