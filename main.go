package main

import (
	"context"
	"log"

	"github.com/egoist/mygo"

	"yszhp-mygo-spike/internal/auth"
	"yszhp-mygo-spike/internal/catalog"
	"yszhp-mygo-spike/internal/config"
	"yszhp-mygo-spike/internal/index"
	"yszhp-mygo-spike/internal/mirror"
	"yszhp-mygo-spike/internal/search"
	"yszhp-mygo-spike/internal/securestore"
	"yszhp-mygo-spike/internal/store"
	"yszhp-mygo-spike/internal/system"
)

// appKey is referenced so the linker keeps config.AppKey (and its -X
// injected value) in the binary: a blank assignment alone lets -X resolve
// the symbol, but the linker then drops the unreferenced variable (verified:
// the injected value only survives `go build -ldflags "-s -w"` when the
// variable is really read).
func main() {
	// Pin the app name before anything resolves a user-data path:
	// App.Name() otherwise defaults to the executable name, which under
	// `go run` / `mygo generate` is a temp binary (the DB would land in a
	// different directory every run). "yszhp" matches mygo.config.ts.
	mygo.App.SetName("yszhp")

	if config.AppKey == "" {
		// No secret value is logged here, only the fact that it is empty.
		log.Print("X-App-Key not configured (MIRROR_APP_KEY was empty at build time); mirror requests will omit the header")
	}

	// M1 services (binding registration only; implementations live in
	// internal/). Token storage is the native Keystore-backed store
	// (internal/securestore); the memory TokenStore is only the fallback
	// when the platform has no native implementation, and tokens in it
	// do not survive a restart.
	tokenStore, nativeStore := securestore.NewTokenStore()
	if nativeStore {
		log.Print("securestore: native Keystore token store")
	} else {
		log.Print("securestore: native store unavailable; using memory token store (tokens will not survive restart)")
	}
	authSvc := auth.NewService(tokenStore)
	st := openStore()
	// M2 index: the remote yszhp-mirror-index v1 document is fetched
	// from the mirror nodes (public, no auth) and rebuilt into the
	// local SQLite store. The source station is shut down, so there is
	// no directory-listing API any more; the catalog reads only this
	// local index.
	indexSvc := index.NewService(st)
	catalogSvc := catalog.NewService(authSvc, catalog.WithStore(st),
		catalog.WithIndexRefresh(indexSvc.Refresh),
		catalog.WithPinyinKeys(func(input string) (string, string) {
			keys := search.BuildPinyinKeys(input)
			return keys.Full, keys.Abbr
		}))
	searchSvc := search.NewService(st, catalogSvc)
	// M2 download engine (mirror-only): primary dl, fallback us1,
	// X-App-Key auth, Range resume. A creation failure only disables
	// downloads; the app still boots (same degrade-gracefully pattern
	// as openStore above).
	mirrorSvc, err := mirror.NewService(st, mirror.WithAppKey(config.AppKey))
	if err != nil {
		log.Printf("mirror: cannot create download service (%v); downloads unavailable", err)
	} else {
		if err := mirrorSvc.Initialize(context.Background()); err != nil {
			log.Printf("mirror: cold-start reconcile failed (%v)", err)
		}
		mygo.BindAs("Mirror", mirrorSvc)
	}
	mygo.BindAs("Auth", auth.NewAPI(authSvc))
	mygo.BindAs("Catalog", catalogSvc)
	mygo.BindAs("Search", searchSvc)
	// Index sync runs once in the background at startup (never blocks
	// the first screen); the catalog page also offers a manual refresh.
	indexSvc.SyncInBackground()
	// System: minimal PreferencesStore (plan §4 System API). The
	// Preferences plugin is Go-side only (M0.5 smoke.go), so the
	// frontend reaches it through this binding, never directly.
	mygo.BindAs("System", system.PreferencesStore{})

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

// openStore opens the SQLite index at the default path
// (<user-data>/db/yszhp.sqlite). If that fails the app still boots with a
// memory store (index not persisted); the failure is logged, never silent.
func openStore() store.Store {
	path, err := store.DefaultDBPath()
	if err != nil {
		log.Printf("store: cannot resolve DB path (%v); using memory store", err)
		return store.NewMemoryStore()
	}
	s, err := store.OpenSQLiteStore(context.Background(), path)
	if err != nil {
		log.Printf("store: cannot open %s (%v); using memory store", path, err)
		return store.NewMemoryStore()
	}
	return s
}
