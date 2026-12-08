#!/usr/bin/env sh
# Install groot from GitHub releases.
# Usage: curl -fsSL https://raw.githubusercontent.com/hrodrig/groot/main/scripts/install.sh | sh
# Or: BINDIR=~/bin sh install.sh
# Pin a release: VERSION=v1.3.5 sh install.sh
#
# Integrity: fail-closed SHA-256 check against checksums.txt.
# Authenticity: if cosign is on PATH, verify checksums.txt.sigstore.json
# (sigstore bundle published by GoReleaser keyless signing).

set -e

REPO="hrodrig/groot"
BINDIR="${BINDIR:-/usr/local/bin}"
VERSION="${VERSION:-latest}"

detect_platform() {
  _os=""
  _arch=""
  _ext="tar.gz"

  case "$(uname -s)" in
    Linux)   _os="linux" ;;
    Darwin)  _os="darwin" ;;
    FreeBSD) _os="freebsd" ;;
    OpenBSD) _os="openbsd" ;;
    NetBSD)  _os="netbsd" ;;
    MINGW*|MSYS*|CYGWIN*) _os="windows" ;;
    *)
      echo "Unsupported OS: $(uname -s)" >&2
      exit 1
      ;;
  esac

  case "$(uname -m)" in
    x86_64|amd64) _arch="amd64" ;;
    aarch64|arm64) _arch="arm64" ;;
    armv7l|armv6l) _arch="arm" ;;
    *)
      echo "Unsupported arch: $(uname -m)" >&2
      exit 1
      ;;
  esac

  if [ "$_os" = "windows" ]; then
    _ext="zip"
  fi

  echo "${_os} ${_arch} ${_ext}"
}

get_latest_tag() {
  _api="https://api.github.com/repos/${REPO}/releases/latest"
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL "${_api}" | grep '"tag_name"' | head -1 | sed -E 's/.*"tag_name"[[:space:]]*:[[:space:]]*"([^"]+)".*/\1/'
  elif command -v wget >/dev/null 2>&1; then
    wget -qO- "${_api}" | grep '"tag_name"' | head -1 | sed -E 's/.*"tag_name"[[:space:]]*:[[:space:]]*"([^"]+)".*/\1/'
  else
    echo "curl or wget required" >&2
    exit 1
  fi
}

normalize_tag() {
  case "$1" in
    v*) echo "$1" ;;
    *) echo "v$1" ;;
  esac
}

main() {
  _platform=$(detect_platform)
  _os=$(echo "${_platform}" | awk '{print $1}')
  _arch=$(echo "${_platform}" | awk '{print $2}')
  _ext=$(echo "${_platform}" | awk '{print $3}')

  if [ "$VERSION" = "latest" ]; then
    _tag=$(get_latest_tag)
  else
    _tag=$(normalize_tag "$VERSION")
  fi

  _name="groot_${_tag}_${_os}_${_arch}"
  _url="https://github.com/${REPO}/releases/download/${_tag}/${_name}.${_ext}"
  _bin_name="groot"
  if [ "$_os" = "windows" ]; then
    _bin_name="groot.exe"
  fi

  echo "Installing groot ${_tag} (${_os}/${_arch}) to ${BINDIR}"

  _tmpdir=$(mktemp -d)
  trap 'rm -rf "${_tmpdir}"' EXIT

  _archive="${_tmpdir}/archive.${_ext}"
  _checksums_url="https://github.com/${REPO}/releases/download/${_tag}/checksums.txt"
  _bundle_url="https://github.com/${REPO}/releases/download/${_tag}/checksums.txt.sigstore.json"

  _download() {
    _dest="$1"
    _src="$2"
    if command -v curl >/dev/null 2>&1; then
      curl -fsSL -o "${_dest}" "${_src}"
    else
      wget -q -O "${_dest}" "${_src}"
    fi
  }

  _download "${_archive}" "${_url}"
  _download "${_tmpdir}/checksums.txt" "${_checksums_url}"

  (
    cd "${_tmpdir}"
    mv -f "archive.${_ext}" "${_name}.${_ext}"
    # Require an exact checksum line for this artifact (no --ignore-missing:
    # that flag exits 0 on Linux when the artifact is absent from the list).
    _cksum_line=$(grep " ${_name}.${_ext}\$" checksums.txt) || {
      echo "checksum entry missing for ${_name}.${_ext}" >&2
      exit 1
    }
    if command -v sha256sum >/dev/null 2>&1; then
      printf '%s\n' "${_cksum_line}" | sha256sum -c -
    elif command -v shasum >/dev/null 2>&1; then
      printf '%s\n' "${_cksum_line}" | shasum -a 256 -c -
    else
      echo "sha256sum or shasum required to verify download" >&2
      exit 1
    fi
  )
  mv -f "${_tmpdir}/${_name}.${_ext}" "${_archive}"

  if command -v cosign >/dev/null 2>&1; then
    _download "${_tmpdir}/checksums.txt.sigstore.json" "${_bundle_url}"
    cosign verify-blob \
      --bundle "${_tmpdir}/checksums.txt.sigstore.json" \
      --certificate-identity-regexp '^https://github\.com/hrodrig/groot/\.github/workflows/release\.yml@refs/tags/v[0-9.]+$' \
      --certificate-oidc-issuer 'https://token.actions.githubusercontent.com' \
      "${_tmpdir}/checksums.txt"
  else
    echo "warning: cosign not found; skipped signature verification of checksums.txt" >&2
  fi

  if [ "$_ext" = "zip" ]; then
    if command -v unzip >/dev/null 2>&1; then
      unzip -q -o "${_tmpdir}/archive.${_ext}" -d "${_tmpdir}"
    else
      echo "unzip required for Windows" >&2
      exit 1
    fi
  else
    tar -xzf "${_tmpdir}/archive.${_ext}" -C "${_tmpdir}"
  fi

  _binary="${_tmpdir}/${_bin_name}"
  if [ ! -f "${_binary}" ]; then
    _binary="${_tmpdir}/${_name}/${_bin_name}"
  fi
  if [ ! -f "${_binary}" ]; then
    echo "Binary not found in archive" >&2
    exit 1
  fi

  mkdir -p "${BINDIR}"
  if [ -w "${BINDIR}" ]; then
    cp "${_binary}" "${BINDIR}/${_bin_name}"
    chmod +x "${BINDIR}/${_bin_name}"
  else
    echo "Need sudo to write to ${BINDIR}"
    sudo cp "${_binary}" "${BINDIR}/${_bin_name}"
    sudo chmod +x "${BINDIR}/${_bin_name}"
  fi

  echo "Installed: ${BINDIR}/${_bin_name}"
  "${BINDIR}/${_bin_name}" version 2>/dev/null || true
}

main
