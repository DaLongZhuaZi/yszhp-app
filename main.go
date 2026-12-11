package main

import (
	"context"
	"log"
	"runtime"

	"github.com/egoist/mygo"

	"yszhp-mygo-spike/internal/apiclient"
	"yszhp-mygo-spike/internal/auth"
	"yszhp-mygo-spike/internal/catalog"
	"yszhp-mygo-spike/internal/config"
	"yszhp-mygo-spike/internal/harness"
	"yszhp-mygo-spike/internal/index"
	"yszhp-mygo-spike/internal/library"
	"yszhp-mygo-spike/internal/mirror"
	"yszhp-mygo-spike/internal/office"
	"yszhp-mygo-spike/internal/reader"
	"yszhp-mygo-spike/internal/search"
	"yszhp-mygo-spike/internal/securestore"
	"yszhp-mygo-spike/internal/store"
	"yszhp-mygo-spike/internal/system"
	"yszhp-mygo-spike/internal/updater"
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
	// different directory every run). Keep the existing data directory when
	// package display names change.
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
	apiClient := apiclient.NewClient(apiclient.WithAppKey(config.AppKey))
	authSvc := auth.NewService(tokenStore, auth.WithAPIClient(apiClient))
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
	mirrorSvc, err := mirror.NewService(st, mirror.WithAppKey(config.AppKey), mirror.WithPreviewURL(func(ctx context.Context, id int64) (string, error) {
		result, err := apiClient.RequestPreviewToken(ctx, id, nil)
		if err != nil {
			return "", err
		}
		return result.URL, nil
	}))
	if err != nil {
		log.Printf("mirror: cannot create download service (%v); downloads unavailable", err)
	} else {
		if err := mirrorSvc.Initialize(context.Background()); err != nil {
			log.Printf("mirror: cold-start reconcile failed (%v)", err)
		}
		mygo.BindAs("Mirror", mirrorSvc)
	}
	// M3 library: offline registry (cached_files), favorites, recent
	// items, reading progress. Needs the SQLite store; without it the
	// app still boots with the library unavailable (same
	// degrade-gracefully pattern as the mirror above).
	var libSvc *library.Service
	vaultDir := ""
	if p, ok := st.(store.DBProvider); ok {
		libOpts := []library.Option{}
		if ps, ok := st.(interface{ Path() string }); ok && ps.Path() != "" {
			libOpts = append(libOpts, library.WithDBPath(ps.Path()))
		}
		libSvc, err = library.NewService(p.DB(), libOpts...)
		if err != nil {
			log.Printf("library: cannot create service (%v); offline library unavailable", err)
			libSvc = nil
		} else {
			mygo.BindAs("Library", libSvc)
			// Download completion registers the finished file in the
			// tier the task was downloaded in (offline for files the
			// user keeps, preview for transient render artifacts
			// such as companion PDFs). Fingerprint is passed empty so
			// RegisterDownload computes it from the local file's
			// stat (size|mtime) — the same basis RefreshFromDisk
			// uses. Never pass the download ETag: it is a different
			// format from ComputeFingerprint(size|modified|hashInfo).
			if mirrorSvc != nil {
				mirrorSvc.OnCompleted = func(t *mirror.DownloadTask) {
					if err := libSvc.RegisterDownload(t.RemotePath, t.LocalPath, t.Subject, t.DownloadedBytes, "", t.Tier); err != nil {
						log.Printf("library: register download %s failed (%v)", t.RemotePath, err)
					}
				}
			}
			// Watch the vault directory (Mirror's download dir) for
			// external changes; the watcher refreshes the registry
			// on change and never deletes files. RegisterBackgroundHandlers
			// wires the periodic library-sync task (index refresh +
			// fingerprint comparison, no downloads).
			if vaultDir, err = mirror.DefaultDownloadDir(); err != nil {
				log.Printf("library: cannot resolve vault dir (%v); watch disabled", err)
				vaultDir = ""
			} else {
				mygo.Use(library.WatchPlugin(vaultDir))
			}
			library.RegisterBackgroundHandlers(libSvc, indexSvc.Refresh)
			// M4 reader: serves already-downloaded vault files to the
			// pdf.js frontend over the yszhp-files:// scheme (Range
			// capable). The scheme must be registered before the
			// window is created (mygo.App.Run below); the binding
			// itself only reads cached_files. A creation failure only
			// disables the in-app reader; the app still boots.
			readerSvc, rerr := reader.NewService(p.DB())
			if rerr != nil {
				log.Printf("reader: cannot create service (%v); PDF reader unavailable", rerr)
			} else {
				mygo.BindAs("Reader", readerSvc)
			}
			// M4 office: resolves one remote path to its index node
			// + local download state for the four-level Office
			// viewer page. Same degrade-gracefully pattern.
			officeSvc, oerr := office.NewService(st, p.DB())
			if oerr != nil {
				log.Printf("office: cannot create service (%v); Office viewer unavailable", oerr)
			} else {
				mygo.BindAs("Office", officeSvc)
			}
			if vaultDir != "" {
				if err := reader.RegisterFileScheme(vaultDir); err != nil {
					log.Printf("reader: file scheme unavailable (%v)", err)
				}
			}
		}
	} else {
		log.Print("library: store has no SQLite database; offline library unavailable")
	}
	mygo.BindAs("Auth", auth.NewAPI(authSvc))
	mygo.BindAs("Catalog", catalogSvc)
	mygo.BindAs("Search", searchSvc)
	harnessOpts := []harness.Option{}
	if libSvc != nil {
		harnessOpts = append(harnessOpts, harness.WithLibrary(libSvc))
	}
	harnessSvc := harness.NewService(apiClient, authSvc, st, indexSvc, harnessOpts...)
	mygo.BindAs("Harness", harnessSvc)
	// Index sync runs once in the background at startup (never blocks
	// the first screen); the catalog page also offers a manual refresh.
	indexSvc.SyncInBackground()
	// System: minimal PreferencesStore (plan §4 System API). The
	// Preferences plugin is Go-side only (M0.5 smoke.go), so the
	// frontend reaches it through this binding, never directly.
	mygo.BindAs("System", system.PreferencesStore{})

	// M6c updater: check + download + verify against the mirror feed
	// (internal/updater). A creation failure only disables the update
	// check; the app still boots. The current version comes from
	// mygo.App.Version() (mygo.config.ts); the versionCode is derived
	// from it with mygo's own major*10000+minor*100+patch rule, which
	// matches the explicitly pinned versionCode in the config.
	if updaterSvc, uerr := updater.NewService(mygo.App.Version(), updater.WithPlatform(runtime.GOOS, runtime.GOARCH)); uerr != nil {
		log.Printf("updater: cannot create service (%v); update checks unavailable", uerr)
	} else {
		mygo.BindAs("Updater", updaterSvc)
	}

	mygo.App.WhenReady(func() {
		// M3: the vault watcher and the background sync schedule need
		// the app loop running; start them off the main goroutine.
		if libSvc != nil && vaultDir != "" {
			go library.WatchVault(context.Background(), vaultDir, libSvc)
			go func() {
				if err := library.ScheduleLibrarySync(context.Background()); err != nil {
					log.Printf("library: schedule sync failed (%v)", err)
				}
			}()
		}
		mygo.NewWindow(mygo.WindowOptions{
			Title:           "云上资料库",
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
