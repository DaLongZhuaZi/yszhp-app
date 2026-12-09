// Updater service: thin frontend facade over the Go Updater binding.
//
// NOTE: this file imports Updater / UpdateInfo / Status / Progress from
// ../mygo, which only exist after main.go binds the Updater service and
// `mygo generate` regenerates src/mygo.ts (Go methods CheckForUpdate /
// DownloadUpdate / GetStatus / ShareDownloadedAPK ->
// updater.checkForUpdate / downloadUpdate / getStatus /
// shareDownloadedAPK; the package-level ProgressEvent becomes
// events.updateProgress). Do not hand-edit src/mygo.ts; regenerate it.
//
// Contract note (M6c): the update channel is check + download + verify
// only. There is no mygo v0.10.0 API that fires the Android package
// installer (Shell.OpenPath is an ACTION_SEND share sheet on Android),
// so installation is a user-confirmed sideload: DownloadUpdate returns
// the verified APK path in the app's external files dir and the settings
// page shows the tap-to-install steps. The system installer then checks
// the APK's release signature against the installed app.
import {
  Updater,
  events,
  type Progress,
  type Status,
  type UpdateInfo,
} from "../platform/bridge";

export type { Progress, Status, UpdateInfo };

/** Check the mirror feed for a newer version; null = up to date. */
export function checkForUpdate(): Promise<UpdateInfo | null> {
  return Updater.checkForUpdate();
}

/**
 * Download the newer APK (re-checks the feed first), verifying size,
 * sha256 and the Ed25519 signature before leaving the file in place.
 * Resolves to the absolute path of the verified APK. Rejects with
 * "no update available" when up to date, and with the signing-key
 * error while the release keypair is not yet configured.
 */
export function downloadUpdate(): Promise<string> {
  return Updater.downloadUpdate();
}

/** Updater state for the settings page (current version, last check, downloaded path). */
export function getStatus(): Promise<Status> {
  return Updater.getStatus();
}

/**
 * Open the system share sheet for a downloaded APK (a convenience for
 * handing the file to a file manager; it does not install anything).
 */
export function shareDownloadedApk(path: string): Promise<void> {
  return Updater.shareDownloadedAPK(path);
}

/** Subscribe to download progress (bytes downloaded / total). */
export function onUpdateProgress(
  listener: (p: Progress) => void,
): () => void {
  return events.updateProgress.on(listener);
}
