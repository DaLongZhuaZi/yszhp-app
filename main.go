package main

import (
	"log"

	"github.com/egoist/mygo"

	"yszhp-mygo-spike/internal/config"
)

// appKey is referenced so the linker keeps config.AppKey (and its -X
// injected value) in the binary: a blank assignment alone lets -X resolve
// the symbol, but the linker then drops the unreferenced variable (verified:
// the injected value only survives `go build -ldflags "-s -w"` when the
// variable is really read).
func main() {
	if config.AppKey == "" {
		// No secret value is logged here, only the fact that it is empty.
		log.Print("X-App-Key not configured (MIRROR_APP_KEY was empty at build time); mirror requests will omit the header")
	}
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:           "云上杂货铺",
			Width:           960,
			Height:          640,
			MinWidth:        480,
			MinHeight:       360,
			BackgroundColor: "light-dark(#f6f7f9, #0f1115)", // the page's --bg in src/style.css
			// Opens where the user left it last time.
			StateKey: "main",
			// The frontend: devUrl during `mygo dev`, frontendDist
			// embedded by `mygo build` otherwise (see mygo.json).
			URL: "/",
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
