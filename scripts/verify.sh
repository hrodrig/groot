#!/usr/bin/env sh
# Verify a groot release artifact against checksums.txt and optional cosign bundle.
#
# Usage:
#   ./scripts/verify.sh path/to/groot_v1.3.6_linux_amd64.tar.gz
#   VERSION=v1.3.6 ./scripts/verify.sh path/to/artifact
#
# Downloads checksums.txt (+ checksums.txt.sigstore.json when cosign is present)
# from the GitHub Release matching VERSION or the artifact basename version.
#
# Keyless cosign identity (release workflow OIDC):
#   certificate-identity-regexp:
#     ^https://github\.com/hrodrig/groot/\.github/workflows/release\.yml@refs/tags/v[0-9.]+$
#   certificate-oidc-issuer:
#     https://token.actions.githubusercontent.com

set -e

REPO="hrodrig/groot"
COSIGN_IDENTITY_REGEXP='^https://github\.com/hrodrig/groot/\.github/workflows/release\.yml@refs/tags/v[0-9.]+$'
COSIGN_OIDC_ISSUER='https://token.actions.githubusercontent.com'

usage() {
  echo "Usage: VERSION=vX.Y.Z $0 <artifact-path>" >&2
  echo "   or: $0 <path/to/groot_vX.Y.Z_linux_amd64.tar.gz>" >&2
  exit 1
}

[ "$#" -eq 1 ] || usage
ARTIFACT=$1
[ -f "$ARTIFACT" ] || {
  echo "artifact not found: $ARTIFACT" >&2
  exit 1
}

_basename=$(basename "$ARTIFACT")

normalize_tag() {
  case "$1" in
    v*) echo "$1" ;;
    *) echo "v$1" ;;
  esac
}

if [ -n "${VERSION:-}" ]; then
  _tag=$(normalize_tag "$VERSION")
else
  # groot_v1.3.6_linux_amd64.tar.gz or groot_v1.3.6_amd64.deb → v1.3.6
  _ver=$(echo "$_basename" | sed -E 's/^groot_v?([0-9]+\.[0-9]+\.[0-9]+).*/\1/')
  if [ -z "$_ver" ] || [ "$_ver" = "$_basename" ]; then
    echo "cannot infer version from $_basename; set VERSION=vX.Y.Z" >&2
    exit 1
  fi
  _tag="v${_ver}"
fi

_tmpdir=$(mktemp -d)
trap 'rm -rf "${_tmpdir}"' EXIT

_download() {
  _dest="$1"
  _src="$2"
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL -o "${_dest}" "${_src}"
  elif command -v wget >/dev/null 2>&1; then
    wget -q -O "${_dest}" "${_src}"
  else
    echo "curl or wget required" >&2
    exit 1
  fi
}

_checksums_url="https://github.com/${REPO}/releases/download/${_tag}/checksums.txt"
_bundle_url="https://github.com/${REPO}/releases/download/${_tag}/checksums.txt.sigstore.json"

echo "Verifying ${_basename} against ${_tag} checksums"
_download "${_tmpdir}/checksums.txt" "${_checksums_url}"

# Copy artifact under its release basename for checksum line matching.
cp -f "$ARTIFACT" "${_tmpdir}/${_basename}"

(
  cd "${_tmpdir}"
  # Require an exact checksum line for this artifact. A missing entry must fail
  # even when sha256sum -c exits 0 on empty input (Darwin and some BusyBox builds).
  _cksum_line=""
  while IFS= read -r _line || [ -n "${_line}" ]; do
    _file=${_line#* }
    _file=${_file# }
    _file=${_file#\*}
    if [ "${_file}" = "${_basename}" ]; then
      _cksum_line=${_line}
      break
    fi
  done < checksums.txt
  if [ -z "${_cksum_line}" ]; then
    echo "checksum entry missing for ${_basename}" >&2
    exit 1
  fi
  if command -v sha256sum >/dev/null 2>&1; then
    printf '%s\n' "${_cksum_line}" | sha256sum -c -
  elif command -v shasum >/dev/null 2>&1; then
    printf '%s\n' "${_cksum_line}" | shasum -a 256 -c -
  else
    echo "sha256sum or shasum required" >&2
    exit 1
  fi
)

if command -v cosign >/dev/null 2>&1; then
  _download "${_tmpdir}/checksums.txt.sigstore.json" "${_bundle_url}"
  cosign verify-blob \
    --bundle "${_tmpdir}/checksums.txt.sigstore.json" \
    --certificate-identity-regexp "${COSIGN_IDENTITY_REGEXP}" \
    --certificate-oidc-issuer "${COSIGN_OIDC_ISSUER}" \
    "${_tmpdir}/checksums.txt"
  echo "checksum + cosign OK"
else
  echo "warning: cosign not found; checksum OK, signature skipped" >&2
fi
