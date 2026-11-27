# Mock update feed (M0.5 smoke only)

- `update-android-amd64.json`: manifest for fake version 0.2.0.
- `mock-0.2.0.tar.gz`: placeholder archive (one text file), NOT an app.
  Never install it; the M0.5 smoke only calls `Updater.Check` and reads the
  available version. The signing keypair was generated in the sandbox for
  this mock and the private key was discarded (never stored).
- Real updates (M6) will use real GitHub releases, not this directory.
