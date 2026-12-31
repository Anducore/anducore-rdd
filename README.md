# Remote Data Drive (RDD)

**Anducore RDD** connects remote storage — LAN shares and cloud providers —
and mounts them as native drives on Windows, Linux and macOS.

Two mount modes:

- **Shared drive** (per-user): mounted in your session, like a mapped drive.
- **Local disk** (system-wide): mounted by the RDD system service, visible to
  every user of the machine and behaving like a real local disk.

Planned providers include SMB/CIFS, FTP(S), SFTP, WebDAV, S3-compatible,
OneDrive, SharePoint, Google Drive, Mega, Dropbox and more (backed by the
rclone backend ecosystem).

## Status

Early scaffold — see `AGENTS.md` for the development plan and roadmap.

## Layout

```
cmd/rdd         CLI client
cmd/rdd-daemon  system service (mount engine, credentials, IPC)
internal/       mount, providers, vault, ipc, service
packaging/      installers per OS
```

## Build

```sh
go build ./...        # or: make build
```

Requires Go ≥ 1.27. CGO + a C toolchain (MinGW-w64 on Windows) and WinFsp are
required once the mount engine lands.

## License

GNU General Public License v3.0 — see `LICENSE`.
