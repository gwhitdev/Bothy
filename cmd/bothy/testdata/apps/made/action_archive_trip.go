package main

import "bothy"

// ArchiveTrip is the input of the action archive_trip.
type ArchiveTrip struct {
	ID string `max:"40"`
}

// addArchiveTrip declares the action archive_trip. bothy wrote the first version from this sentence:
//
//	bothy create action archive_trip with id
func addArchiveTrip(app *bothy.App) {
	bothy.Action(app, "archive_trip", "Archive trip.", bothy.SignedIn,
		func(c *bothy.Ctx, in ArchiveTrip) (struct{}, error) {
			// Write the work of the action here. It runs in one transaction: if it
			// returns an error, each change goes back. Until then, it says so.
			return struct{}{}, bothy.Fail(501, "The action archive_trip is not written yet.")
		})
}
