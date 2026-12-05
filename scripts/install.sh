#!/usr/bin/env bash
# Copyright 2025 eat-pray-ai & OpenWaygate
# SPDX-License-Identifier: Apache-2.0

set -euo pipefail

REPO="github.com/eat-pray-ai/yutu"
INSTALL_DIR="${YUTU_INSTALL_DIR:-${XDG_BIN_HOME:-${HOME}/.local/bin}}"
VERSION="${YUTU_VERSION:-latest}"
TMP_FILE=""
TMP_SUM=""

cleanup() {
  rm -f "${TMP_FILE}" "${TMP_SUM}"
}
trap cleanup EXIT

sha256_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    return 1
  fi
}

main() {
  if ! command -v curl >/dev/null 2>&1; then
    echo "Error: curl is required to install yutu." >&2
    exit 1
  fi

  local os arch
  case "$(uname -s)" in
    Linux) os="linux" ;;
    Darwin) os="darwin" ;;
    *)
      echo "Unsupported OS: $(uname -s)" >&2
      echo "Report: https://${REPO}/issues" >&2
      exit 1
      ;;
  esac

  case "$(uname -m)" in
    x86_64 | amd64) arch="amd64" ;;
    aarch64 | arm64) arch="arm64" ;;
    *)
      echo "Unsupported architecture: $(uname -m)" >&2
      echo "Report: https://${REPO}/issues" >&2
      exit 1
      ;;
  esac

  if [[ "${os}" == "darwin" && "${arch}" == "amd64" ]]; then
    if [[ "$(sysctl -n sysctl.proc_translated 2>/dev/null || echo 0)" == "1" ]]; then
      arch="arm64"
    fi
  fi

  local base_url file
  if [[ "${VERSION}" == "latest" ]]; then
    base_url="https://${REPO}/releases/latest/download"
  else
    base_url="https://${REPO}/releases/download/v${VERSION#v}"
  fi
  file="yutu-${os}-${arch}"

  mkdir -p "${INSTALL_DIR}"
  TMP_FILE="$(mktemp "${INSTALL_DIR}/.yutu.XXXXXX")"
  TMP_SUM="$(mktemp)"

  curl --proto '=https' --tlsv1.2 -sSfL "${base_url}/${file}" -o "${TMP_FILE}"

  if curl --proto '=https' --tlsv1.2 -sSfL "${base_url}/checksums.txt" -o "${TMP_SUM}" 2>/dev/null; then
    local expected actual
    expected="$(awk -v f="${file}" '$2 == f || $2 == ("*" f) { print $1; exit }' "${TMP_SUM}")"
    if [[ -z "${expected}" ]]; then
      echo "Error: checksum for ${file} not found in checksums.txt" >&2
      exit 1
    fi
    if actual="$(sha256_file "${TMP_FILE}")"; then
      if [[ "${actual}" != "${expected}" ]]; then
        echo "Error: checksum mismatch for ${file}" >&2
        echo "  expected: ${expected}" >&2
        echo "  actual:   ${actual}" >&2
        exit 1
      fi
    else
      echo "Warning: sha256sum/shasum not found, skipping checksum verification." >&2
    fi
  else
    echo "Warning: checksums.txt not available for this release, skipping checksum verification." >&2
  fi

  chmod +x "${TMP_FILE}"
  mv -f "${TMP_FILE}" "${INSTALL_DIR}/yutu"
  TMP_FILE=""
  "${INSTALL_DIR}/yutu" version

  if command -v npx >/dev/null 2>&1; then
    echo "Installing skill..."
    if npx --yes skills add eat-pray-ai/yutu --skill youtube-automation -y </dev/null; then
      echo "Skill installed."
    else
      echo "Skill install failed. Run manually:" >&2
      echo "  npx skills add eat-pray-ai/yutu --skill youtube-automation" >&2
    fi
  else
    echo "Skill skipped: npx not found."
  fi

  cat <<EOF

yutu🐰 installed:
  ${INSTALL_DIR}/yutu
EOF

  if [[ ":${PATH}:" != *":${INSTALL_DIR}:"* ]]; then
    echo ""
    echo "Add ${INSTALL_DIR} to PATH if needed."
  fi
}

main "$@"
