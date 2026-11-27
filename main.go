package main

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/fetch"
	"github.com/egoist/mygo/plugins/updater"
)

// Greeter is callable from the frontend: `mygo generate` turns its methods
// into typed TypeScript functions in src/mygo.ts.
type Greeter struct{}

// Greet returns a greeting for name.
func (Greeter) Greet(name string) string {
	if name == "" {
		name = "stranger"
	}
	return "Hello, " + name + "! This message comes from Go."
}

// SystemInfo describes the machine the app runs on.
type SystemInfo struct {
	OS        string `json:"os"`
	Arch      string `json:"arch"`
	GoVersion string `json:"goVersion"`
}

// Info returns information about the system.
func (Greeter) Info() SystemInfo {
	return SystemInfo{OS: runtime.GOOS, Arch: runtime.GOARCH, GoVersion: runtime.Version()}
}

// Mirror talks to the yszhp mirror (the real backend the app will use).
type Mirror struct{}

// SmokeResult is the outcome of the smoke download.
type SmokeResult struct {
	Status int    `json:"status"`
	Bytes  int    `json:"bytes"`
	Want   int    `json:"want"`
	OK     bool   `json:"ok"`
	Error  string `json:"error"`
}

// DownloadSmoke fetches the smoke-test PDF from the mirror with the
// main-site Referer (one of the two accepted auth methods) and reports
// the byte count. The expected file is 380042 bytes.
func (Mirror) DownloadSmoke() SmokeResult {
	const want = 380042
	u := &url.URL{
		Scheme: "https",
		Host:   "dl.superterra.online:7443",
		Path:   "/dl/中文类/复习资料/语言学概论知识梳理(期末重点).pdf",
	}
	req, err := http.NewRequest("GET", u.String(), nil)
	if err != nil {
		return SmokeResult{Want: want, Error: err.Error()}
	}
	req.Header.Set("Referer", "https://yszhp.gyrs.xyz")
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return SmokeResult{Want: want, Error: err.Error()}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return SmokeResult{Status: resp.StatusCode, Want: want, Error: err.Error()}
	}
	return SmokeResult{
		Status: resp.StatusCode,
		Bytes:  len(body),
		Want:   want,
		OK:     resp.StatusCode == 200 && len(body) == want,
		Error:  fmt.Sprintf("HTTP %d", resp.StatusCode),
	}
}

// Tick is sent to the page every second.
var Tick = mygo.NewEvent[time.Time]("tick")

func main() {
	// M0.5: page-driven Fetch plugin (the smoke's fetch calls run through it).
	mygo.Use(fetch.Plugin)
	// M0.5: updater plugin with automatic checks off; the smoke triggers
	// checks explicitly against the mock feed (see smoke.go).
	mygo.Use(updater.New(updater.Options{DisableAutomaticChecks: true}))
	// The updater smoke reads the embedded mock feed, never the network.
	mygo.Updater.SetSource(mockFeed{})
	// The background smoke's task handler must exist before App.Run.
	registerBackgroundHandler()

	mygo.Bind(Greeter{})
	mygo.Bind(Mirror{})
	mygo.Bind(Smoke{})

	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:           "yszhp-mygo-spike",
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
		go func() {
			for t := range time.Tick(time.Second) {
				if Tick.Emit(win, t) != nil {
					return // the window was closed
				}
			}
		}()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
