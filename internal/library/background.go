// Package library, background wiring (M3): the Watch plugin
// registration and the Background task registration for the offline
// library.
//
// This file is worker B's; worker A owns library.go (the Service and
// its SQLite methods) in the same package. This file only calls the
// methods the M3 brief contracts (final signatures, settled by the
// coordinator during integration):
//
//   - Service.RefreshFromDisk() (int, error): re-scan the vault
//     directory on disk and reconcile cached_files. It never deletes
//     files: a file that vanished from disk keeps its registry row
//     (it just stops counting as changed), the bytes on disk are
//     untouched either way.
//   - Service.MarkUpdatedOfflineFiles() (int, error): compare the
//     fingerprints cached_files recorded at download time against the
//     current index fingerprints (both read from the same DB) and set
//     remoteHasUpdate where the remote file changed; returns the
//     number of rows newly flagged. It downloads nothing.
//
// The fingerprint data itself comes from the already-refreshed local
// index (the handler runs index refresh first), never from a download.
package library

import (
	"context"
	"io"
	"log"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/background"
	"github.com/egoist/mygo/plugins/watch"
)

// LibrarySyncTask is the Background task name for the offline-library
// periodic sync.
const LibrarySyncTask = "library-sync"

// LibrarySyncChannel is the proposed Android notification channel for
// the sync (see the scheduling note on ScheduleLibrarySync): id and
// user-visible name. The background plugin itself has no notification
// API, so no notification is posted by this handler today; when the
// coordinator wires a notification (push plugin or a native call),
// create this channel and post with the copy below:
//
//	"离线库同步完成，有更新的文件已在离线库中标出"
//
// (One line, no counts: the handler's counts are in the log, and a
// background run must not promise a number it did not verify.)
const (
	LibrarySyncChannelID   = "library-sync"
	LibrarySyncChannelName = "离线库同步"
)

// WatchPlugin registers the watch plugin with a single root,
// "offline-vault", pointing at the offline vault directory — which is
// Mirror's download directory (mirror.DefaultDownloadDir(), i.e.
// <user-data>/downloads; Mirror lays files out mirroring the remote
// path, so the vault IS that directory, not a second copy).
//
// The root is recursive: subject subdirectories change too. The
// plugin only grants pages the right to watch that root (frontend
// `watch("offline-vault", { recursive: true })`); the Go-side watcher
// that actually refreshes the library is WatchVault below, because the
// plugin streams events to pages, not to Go code, and adding the
// @mygo-plugins/watch npm package is out of M3's frontend scope.
//
// The directory is created if missing: watch.New panics in mygo.Use
// when a root does not exist (setup resolves symlinks), and the vault
// legitimately does not exist yet before the first download. If the
// directory cannot be created, the plugin is returned with no roots
// (watch disabled, app still boots) and the failure is logged, never
// silent.
//
// Coordinator line (main.go, after the Mirror service exists so the
// directory is already created by mirror.NewService, before App.Run):
//
//	vaultDir, err := mirror.DefaultDownloadDir()
//	if err != nil {
//		log.Printf("library: cannot resolve vault dir (%v); watch disabled", err)
//	} else {
//		mygo.Use(library.WatchPlugin(vaultDir))
//	}
func WatchPlugin(vaultDir string) mygo.Plugin {
	if err := os.MkdirAll(vaultDir, 0o755); err != nil {
		log.Printf("library: cannot create vault dir %s (%v); watch disabled", vaultDir, err)
		return watch.New(watch.Options{})
	}
	return watch.New(watch.Options{
		Roots: map[string]watch.Root{
			"offline-vault": {Path: vaultDir, Recursive: true},
		},
	})
}

// WatchVault runs a Go-side watcher on the vault directory and calls
// lib.RefreshFromDisk() whenever files change. Start it once, in a
// goroutine, after the app loop is running (e.g. inside
// mygo.App.WhenReady — mygo.WatchFiles needs the app loop), and cancel
// its context to stop it:
//
//	go library.WatchVault(context.Background(), vaultDir, libSvc)
//
// Behavior: every batch of change events triggers exactly one
// RefreshFromDisk. Events for ".part" files (in-progress downloads)
// and for directories are ignored — a half-written file is not a
// library change, and RefreshFromDisk re-scans the whole vault anyway,
// so directory events add nothing. Nothing is ever deleted: a removed
// file keeps its registry row on the next refresh. A refresh failure
// is logged and the watch keeps running; a watch failure
// (directory removed, entry limit) ends the goroutine with a log line
// — the library page still works, it just stops auto-refreshing until
// the next launch.
func WatchVault(ctx context.Context, vaultDir string, lib *Service) {
	w, err := mygo.WatchFiles(ctx, vaultDir, mygo.FileWatchOptions{
		Recursive: true,
		Debounce:  1 * time.Second,
		Ignore: func(path string, isDir bool) bool {
			return strings.HasSuffix(path, ".part")
		},
	})
	if err != nil {
		log.Printf("library: watch vault %s failed (%v); auto-refresh disabled", vaultDir, err)
		return
	}
	defer w.Close()
	for {
		batch, err := w.Next(ctx)
		if err != nil {
			if ctx.Err() != nil || err == io.EOF {
				return
			}
			log.Printf("library: watch vault %s ended (%v); auto-refresh disabled", vaultDir, err)
			return
		}
		if len(batch) == 0 {
			continue
		}
		if n, err := lib.RefreshFromDisk(); err != nil {
			log.Printf("library: refresh from disk failed (%v)", err)
		} else {
			log.Printf("library: vault changed (%d events), refresh saw %d files", len(batch), n)
		}
	}
}

// RegisterBackgroundHandlers registers the "library-sync" background
// task. Call it before App.Run (background.Handle must precede
// App.Run); the refresh function is the index refresh, passed in by
// the coordinator as indexSvc.Refresh (func(context.Context) error).
//
// Coordinator lines (main.go, before App.Run):
//
//	library.RegisterBackgroundHandlers(libSvc, indexSvc.Refresh)
//	// ... inside mygo.App.WhenReady, off the main goroutine:
//	go func() {
//		if err := library.ScheduleLibrarySync(context.Background()); err != nil {
//			log.Printf("library: schedule sync failed (%v)", err)
//		}
//	}()
//
// What one run does, in order, and nothing else:
//  1. refresh(ctx) — refresh the local mirror index (indexSvc.Refresh),
//     so the fingerprint comparison in step 2 sees current remote
//     metadata. No files are downloaded.
//  2. lib.MarkUpdatedOfflineFiles(ctx) — compare cached_files
//     fingerprints against the refreshed index and flag
//     remoteHasUpdate where the remote file changed. No files are
//     downloaded, nothing is deleted, and no file is re-fetched: the
//     user re-downloads a flagged file explicitly from the library
//     page if they want the new version.
//
// A run that returns an error is retried later by the system; a
// successful run only ever updates the registry.
func RegisterBackgroundHandlers(lib *Service, refresh func(context.Context) error) {
	background.Handle(LibrarySyncTask, func(ctx context.Context) error {
		return librarySyncHandler(ctx, lib, refresh)
	})
}

func librarySyncHandler(ctx context.Context, lib *Service, refresh func(context.Context) error) error {
	if refresh != nil {
		if err := refresh(ctx); err != nil {
			log.Printf("library-sync: index refresh failed (%v)", err)
			return err
		}
	}
	updated, err := lib.MarkUpdatedOfflineFiles()
	if err != nil {
		log.Printf("library-sync: mark updated files failed (%v)", err)
		return err
	}
	log.Printf("library-sync: %d offline files have remote updates", updated)
	return nil
}

// ScheduleLibrarySync asks the system to run the "library-sync" task
// on its schedule. Call it off the main goroutine (or with go), e.g.
// once per launch inside WhenReady; re-scheduling with the same
// options is a no-op, so it never postpones a pending run.
//
// Scheduling policy (M3 decision, recorded here):
//   - Every 6h: same cadence as the mirror sync chain (plan §1), so a
//     remote change is flagged within one sync interval and the check
//     never runs more often than the data it compares against changes.
//   - Network: true — the index refresh in step 1 needs the mirror
//     nodes; without a network the run would fail at once and retry.
//     (The fingerprint comparison itself is local, but it is useless
//     against a stale index, so the whole run waits for a network.)
//   - Charging: false, Long: false — a metadata-only run is cheap
//     (one index refresh + one SQLite comparison, no downloads), so it
//     must not wait for the charger or for a rare overnight window;
//     Android gives it ~10 minutes, far more than it needs.
//   - No notification is posted by this handler (the background plugin
//     has no notification API); see LibrarySyncChannel* above for the
//     channel + copy to use when one is wired.
//   - Never used for foreground downloads: the handler downloads
//     nothing, and a background run must never start a download.
func ScheduleLibrarySync(ctx context.Context) error {
	return background.Schedule(ctx, LibrarySyncTask, background.Options{
		Every:   6 * time.Hour,
		Network: true,
	})
}
