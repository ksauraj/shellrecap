#!/usr/bin/env bash
# Installs the latest shellrecap release for this machine and starts it:
#
#   curl -fsSL https://raw.githubusercontent.com/ksauraj/shellrecap/master/setup.sh | bash
#
# The binary is checked against the release's checksums before it's
# installed, into ~/.local/bin (~/bin in Git Bash), or SHELLRECAP_INSTALL_DIR
# if it's set. Set SHELLRECAP_NO_RUN=1 to install without starting it.
#
# Only uses tools that behave the same on macOS (bash 3.2, BSD utilities),
# Linux and Git Bash on Windows. In PowerShell, use setup.ps1 instead.
set -eu

repo="ksauraj/shellrecap"
name="shellrecap"

fail() {
  echo "Error: $*" >&2
  exit 1
}

detect_os() {
  case "$(uname -s)" in
    Darwin) echo darwin ;;
    Linux)
      if [ "$(uname -o 2>/dev/null)" = "Android" ]; then
        echo android
      else
        echo linux
      fi
      ;;
    FreeBSD) echo freebsd ;;
    OpenBSD) echo openbsd ;;
    MINGW* | MSYS* | CYGWIN*) echo windows ;;
    *) fail "unsupported operating system: $(uname -s)" ;;
  esac
}

detect_arch() {
  case "$(uname -m)" in
    x86_64 | amd64)
      # A shell running under Rosetta reports x86_64 on Apple silicon
      if [ "$(uname -s)" = "Darwin" ] && [ "$(sysctl -n hw.optional.arm64 2>/dev/null)" = "1" ]; then
        echo arm64
      else
        echo amd64
      fi
      ;;
    arm64 | aarch64) echo arm64 ;;
    armv6* | armv7* | arm) echo arm ;;
    *) fail "unsupported architecture: $(uname -m)" ;;
  esac
}

# fetch downloads a URL to a file, printing nothing unless it fails
fetch() {
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL -o "$2" "$1"
  elif command -v wget >/dev/null 2>&1; then
    wget -q -O "$2" "$1"
  else
    fail "curl or wget is needed to download $name"
  fi
}

# fetch_sums downloads the release's checksums and says how it went:
# 0 when it did, 1 when the release has none (a 404), 2 when they couldn't
# be fetched, in which case the binary can't be checked
fetch_sums() {
  if command -v curl >/dev/null 2>&1; then
    code=$(curl -sSL -o "$2" -w '%{http_code}' "$1") || return 2
    case "$code" in
      200) return 0 ;;
      404) return 1 ;;
      *) return 2 ;;
    esac
  fi
  rc=0
  wget -q -O "$2" "$1" || rc=$?
  case "$rc" in
    0) return 0 ;;
    8) return 1 ;; # the server answered with an error, like a 404
    *) return 2 ;;
  esac
}

# sha256 prints the SHA-256 of a file
sha256() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | cut -d' ' -f1
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | cut -d' ' -f1
  elif command -v openssl >/dev/null 2>&1; then
    openssl dgst -sha256 "$1" | sed 's/^.*= //'
  fi
}

os=$(detect_os)
arch=$(detect_arch)
ext=""
if [ "$os" = "windows" ]; then
  ext=".exe"
fi
asset="$name-$os-$arch$ext"
base="https://github.com/$repo/releases/latest/download"

if [ -n "${SHELLRECAP_INSTALL_DIR:-}" ]; then
  dir="$SHELLRECAP_INSTALL_DIR"
elif [ "$os" = "windows" ]; then
  # Git Bash puts ~/bin on PATH
  dir="$HOME/bin"
else
  dir="$HOME/.local/bin"
fi
mkdir -p "$dir" || fail "couldn't create $dir"
binary="$dir/$name$ext"

# Download next to where it's installed, so the final move can't leave a
# half-written binary behind, and clean up if anything goes wrong
download="$binary.download"
sums="$binary.sha256"
trap 'rm -f "$download" "$sums"' EXIT

echo "Downloading $name for $os/$arch..." >&2
fetch "$base/$asset" "$download" || fail "couldn't download $base/$asset"

sums_status=0
fetch_sums "$base/checksums.txt" "$sums" || sums_status=$?
if [ "$sums_status" -eq 2 ]; then
  fail "couldn't download the release's checksums to check the binary with, so it wasn't installed; try again"
elif [ "$sums_status" -eq 0 ]; then
  want=$(awk -v f="$asset" '$2 == f || $2 == "*" f { print $1 }' "$sums")
  [ -n "$want" ] || fail "the release's checksums don't list $asset"
  got=$(sha256 "$download")
  [ -n "$got" ] || fail "sha256sum, shasum or openssl is needed to check the download"
  [ "$got" = "$want" ] || fail "the download doesn't match the release's checksum, so it wasn't installed"
  echo "Checked the download against the release's checksums" >&2
else
  # Releases from before checksums were published
  echo "Warning: this release has no checksums, so the download couldn't be checked" >&2
fi

rm -f "$sums"
chmod +x "$download"
mv -f "$download" "$binary"

# Files downloaded through a browser are quarantined on macOS
if [ "$os" = "darwin" ] && command -v xattr >/dev/null 2>&1; then
  xattr -d com.apple.quarantine "$binary" 2>/dev/null || true
fi
echo "Installed $binary" >&2

# Say how to put the folder on PATH, without changing anyone's shell files
case ":$PATH:" in
  *":$dir:"*) ;;
  *\'*)
    echo >&2
    echo "$dir isn't on your PATH yet. Add it to PATH in your shell's startup file to run $name from anywhere." >&2
    ;;
  *)
    echo >&2
    echo "$dir isn't on your PATH yet. To run $name from anywhere:" >&2
    case "$(basename "${SHELL:-}")" in
      zsh) echo "  echo 'export PATH=\"$dir:\$PATH\"' >> ~/.zshrc" >&2 ;;
      fish) echo "  fish_add_path $dir" >&2 ;;
      bash)
        if [ "$os" = "darwin" ]; then
          echo "  echo 'export PATH=\"$dir:\$PATH\"' >> ~/.bash_profile" >&2
        else
          echo "  echo 'export PATH=\"$dir:\$PATH\"' >> ~/.bashrc" >&2
        fi
        ;;
      *) echo "  add $dir to PATH in your shell's startup file" >&2 ;;
    esac
    echo "then open a new terminal." >&2
    ;;
esac

if [ -n "${SHELLRECAP_NO_RUN:-}" ]; then
  exit 0
fi

# Git Bash's own window isn't a Windows console, which the app needs;
# winpty, which comes with Git Bash, provides one
run=""
if [ "$os" = "windows" ] && [ "${TERM_PROGRAM:-}" = "mintty" ] && command -v winpty >/dev/null 2>&1; then
  run="winpty"
fi

trap - EXIT
# When this script is piped into bash, its stdin is the script itself, so
# hand the terminal to the app or it can't read the keyboard
if [ -t 0 ]; then
  exec $run "$binary"
elif (exec </dev/tty) 2>/dev/null; then
  exec $run "$binary" </dev/tty
else
  echo "Run $binary to start it." >&2
fi
