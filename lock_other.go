//go:build !unix

package bothy

import "os"

// There is no lock on this system. Do not start two copies of the app.
func tryLock(*os.File) error { return nil }
