# Source this in git bash on andre's Windows machine before go commands.
#   source scripts/dev-env.sh
export PATH="/c/Users/andre/AppData/Local/Microsoft/WinGet/Packages/BrechtSanders.WinLibs.POSIX.UCRT_Microsoft.Winget.Source_8wekyb3d8bbwe/mingw64/bin:$PATH"
export PATH="/c/Program Files (x86)/WinFsp/bin:$PATH"
export PATH="/c/Program Files/GitHub CLI:$PATH"
export CGO_ENABLED=1
export CGO_CFLAGS="-DFUSE_USE_VERSION=28 -I$(cygpath -m "$(pwd)/third_party/winfsp/inc/fuse")"
