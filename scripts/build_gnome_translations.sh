#!/usr/bin/env bash
#
# Compile GNOME extension gettext catalogs into locale/<lang>/LC_MESSAGES/apsu.mo.
#
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
EXT_DIR="${1:-${ROOT_DIR}/gnome-extension}"
PO_DIR="${EXT_DIR}/po"

if [ ! -d "${PO_DIR}" ]; then
    exit 0
fi

if ! command -v msgfmt >/dev/null 2>&1; then
    echo "[WARNING] msgfmt is not installed; GNOME translations will not be bundled." >&2
    exit 0
fi

rm -rf "${EXT_DIR}/locale"
for po_file in "${PO_DIR}"/*.po; do
    [ -f "${po_file}" ] || continue
    lang="$(basename "${po_file}" .po)"
    target_dir="${EXT_DIR}/locale/${lang}/LC_MESSAGES"
    mkdir -p "${target_dir}"
    msgfmt --check -o "${target_dir}/apsu.mo" "${po_file}"
done
