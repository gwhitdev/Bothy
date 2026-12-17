// An app without accounts and without a menu.
package main

import "bothy"

func main() {
	app := bothy.New("Plain")
	app.Run()
}
