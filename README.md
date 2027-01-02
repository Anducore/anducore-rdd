# Remote Data Drive (RDD)

**Anducore RDD** connects remote storage — LAN shares and cloud providers —
and mounts them as native drives on Windows, Linux and macOS.

Two mount modes:

- **Shared drive** (per-user): mounted in your session, like a mapped drive.
- **Local disk** (system-wide): mounted by the RDD system service, visible to
  every user of the machine and behaving like a real local disk.

Providers (rclone-backed): SMB/CIFS, FTP(S), SFTP, WebDAV, S3-compatible,
OneDrive/SharePoint, Google Drive, Mega, Dropbox — plus `crypt` for
client-side encryption. More rclone backends can be enabled in
`internal/providers/backends.go`.

## Architecture

```
rdd (CLI) ──┐
            ├─► loopback HTTP + bearer token ─► rdd-daemon (service)
GUI (soon) ─┘                                   ├─ mount engine: rclone vfs + cgofuse → WinFsp/FUSE
                                                ├─ connections.json (profiles)
                                                └─ OS secret store (credentials)
```

## Quick start (dev, Windows)

```sh
source scripts/dev-env.sh                        # gcc + WinFsp + CGO flags
go build -tags cmount -o bin/rdd-daemon ./cmd/rdd-daemon
go build -o bin/rdd ./cmd/rdd

# mount a local folder (no daemon needed)
bin/rdd-daemon mount C:\some\folder T: -volname Teste

# or the full daemon flow (rdd auto-spawns the daemon)
bin/rdd conn add rebex -t sftp -o host=test.rebex.net -o user=demo -s pass=password
bin/rdd mount --conn rebex U: --net --volname Rebex
bin/rdd mounts
bin/rdd unmount U:
bin/rdd status
bin/rdd backends                                 # provider option metadata

# raw remote (no saved connection) — plaintext passwords are
# auto-obscured; quote values that contain : or /
bin/rdd mount ":sftp,host=test.rebex.net,user=demo,pass=password:" V:

# --save persists the mount (credentials sealed) and re-mounts it
# automatically when the daemon starts
bin/rdd mount --conn rebex U: --save
```

Validated providers (no OAuth needed): **local, SMB, SFTP, FTP, FTPS,
WebDAV, S3** (tested against local Samba/wsgidav/rclone-serve-s3 servers).
Cloud providers (OneDrive, Google Drive, SharePoint…) come in Fase 2 and
need Anducore OAuth app registration.

## Install (Windows)

Download `rdd-setup-<ver>.exe` or `rdd_windows_amd64.zip` from
[Releases](https://github.com/Anducore/anducore-rdd/releases). The
installer is per-user (no admin), puts the binaries on your PATH and
optionally starts `rdd-tray` at logon. WinFsp must be installed
(`winget install WinFsp.WinFsp`).

`rdd-tray` shows daemon status, active mounts (click to unmount) and an
update indicator.

## Updates

The daemon checks GitHub Releases every 24h. When a newer version
exists, `rdd status` and the tray menu show it:

```sh
bin/rdd update --check   # just check
bin/rdd update           # download, verify sha256, swap, restart daemon
```

## System service (local disk mode)

```sh
bin/rdd-daemon service install    # admin: registers AnducoreRDD service
bin/rdd-daemon service remove
bin/rdd-daemon serve --system     # manual system-mode run (ProgramData)
```

## Layout

```
cmd/rdd         CLI client
cmd/rdd-daemon  daemon/service (mount engine, IPC API, credentials)
cmd/rdd-tray    system tray app (Windows)
installer/      Inno Setup script (per-user install)
internal/updater  self-update from GitHub Releases
internal/
  mount         MountManager (rclone vfs + mountlib, cmount build tag)
  providers     connection profiles + rclone backend registration
  vault         OS secret store (go-keyring)
  ipc           daemon<->client loopback API + discovery + autospawn
  service       Windows service / (systemd, launchd stubs)
  config        per-user and system data dirs
third_party/    vendored WinFsp headers (GPLv3)
scripts/        dev-env.sh and helpers
packaging/      installers (TODO)
```

## Build requirements

- Go ≥ 1.27, CGO, C toolchain (MinGW-w64 on Windows)
- `-tags cmount` for the mount engine (stub backend without it)
- Runtime: WinFsp (Windows), libfuse (Linux), macFUSE/FUSE-T (macOS)
- Build-only needs FUSE headers — WinFsp headers are vendored in
  `third_party/winfsp/inc` (cgofuse loads the DLL at runtime).

## License

GNU General Public License v3.0 — see `LICENSE`.
