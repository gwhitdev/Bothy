package main

import "embed"

// views holds the HTML templates. They are in the program, so the app stays one file.
//
//go:embed views
var views embed.FS
