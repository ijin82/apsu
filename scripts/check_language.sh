#!/usr/bin/env bash
#
# check_language.sh - Fail when non-English text appears outside localization files.
#
# Scans tracked and untracked (non-ignored) repository files for non-Latin script
# letters. Non-Latin UI text is allowed only inside <string> elements of localized
# Android resource files (res/values-*/strings.xml). XML comments and all other
# files must be written in English.
#

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT_DIR}"

# Guard the scripts used by the project's supported localizations and common
# non-Latin writing systems, so a future non-English comment cannot slip through.
NON_LATIN='(?=\p{L})[\p{Cyrillic}\p{Greek}\p{Arabic}\p{Hebrew}\p{Han}\p{Hiragana}\p{Katakana}\p{Hangul}\p{Devanagari}\p{Thai}]'
LOCALE_FILE_RE='^android/app/src/main/res/values-[^/]+/strings\.xml$'
LOCALE_STRING_RE='^[[:space:]]*<string([[:space:]][^>]*)?>.*</string>[[:space:]]*$'
LOCALE_PO_RE='^gnome-extension/po/[^/]+\.po$'
LOCALE_PO_STRING_RE='^[[:space:]]*msgstr([[:space:]].*)?$'

status=0

while IFS= read -r -d '' file; do
    [ -f "${file}" ] || continue

    while IFS= read -r match; do
        [ -n "${match}" ] || continue

        line_no="${match%%:*}"
        content="${match#*:}"

        if [[ "${file}" =~ ${LOCALE_FILE_RE} ]] && [[ "${content}" =~ ${LOCALE_STRING_RE} ]]; then
            continue
        fi

        if [[ "${file}" =~ ${LOCALE_PO_RE} ]] && [[ "${content}" =~ ${LOCALE_PO_STRING_RE} ]]; then
            continue
        fi

        printf 'Non-English text: %s:%s: %s\n' "${file}" "${line_no}" "${content}"
        status=1
    done < <(grep -InP "${NON_LATIN}" -- "${file}" 2>/dev/null || true)
done < <(git ls-files -z -co --exclude-standard)

if [ "${status}" -ne 0 ]; then
    echo ""
    echo "Language audit FAILED: use English outside localized <string> resources."
    exit 1
fi

echo "Language audit passed: no non-English text outside localized <string> resources."
