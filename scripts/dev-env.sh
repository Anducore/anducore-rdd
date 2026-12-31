# Source this in Git Bash before go commands:
#   source scripts/dev-env.sh
# Portable across machines — locates gcc/WinFsp instead of hardcoding.

# gcc (MinGW): already on PATH? else find the WinLibs winget install.
if ! command -v gcc >/dev/null 2>&1; then
  WINGET_PKGS="$LOCALAPPDATA/Microsoft/WinGet/Packages"
  for d in "$WINGET_PKGS"/*/mingw64/bin "$WINGET_PKGS"/*/mingw-w64*/bin; do
    [ -x "$d/gcc.exe" ] && export PATH="$d:$PATH" && break
  done
fi

# WinFsp runtime (needed to actually mount, not just compile)
for d in "/c/Program Files (x86)/WinFsp/bin" "/c/Program Files/WinFsp/bin"; do
  [ -d "$d" ] && export PATH="$d:$PATH" && break
done

# gh CLI
[ -d "/c/Program Files/GitHub CLI" ] && export PATH="/c/Program Files/GitHub CLI:$PATH"

# CGO + vendored WinFsp headers (path must be Windows-style for gcc)
export CGO_ENABLED=1
export CGO_CFLAGS="-DFUSE_USE_VERSION=28 -I$(cygpath -m "$(pwd)/third_party/winfsp/inc/fuse")"
