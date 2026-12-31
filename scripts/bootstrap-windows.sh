#!/usr/bin/env bash
# bootstrap-windows.sh — set up a dev machine for RDD development.
# Run in Git Bash:  bash scripts/bootstrap-windows.sh
#
# Installs: git, Go, MinGW-w64 gcc (CGO), gh CLI, WinFsp (runtime).
# WinFsp dev headers are vendored in third_party/winfsp — no SDK needed.

set -e

echo "=== RDD dev bootstrap (Windows) ==="

for pkg in Git.Git GoLang.Go GitHub.cli BrechtSanders.WinLibs.POSIX.UCRT WinFsp.WinFsp; do
  echo "--- winget install $pkg"
  winget install -e --id "$pkg" --accept-package-agreements --accept-source-agreements --silent || true
done

cat <<'DONE'

=== Done ===
Next steps (new terminal, so PATH updates apply):

  git clone git@github.com:Superard/anducore-rdd.git
  cd anducore-rdd
  source scripts/dev-env.sh        # adjust WinLibs path if version changed
  go build -tags cmount -o bin/rdd-daemon ./cmd/rdd-daemon
  go build -o bin/rdd ./cmd/rdd

Also set git identity for this repo:
  git config user.name  "Andre Ricardo Duarte"
  git config user.email "support@anducore.com"
DONE
