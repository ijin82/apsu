#!/usr/bin/env bash
#
# test.sh - Run all automated checks and print clear skip reasons for missing
# toolchains. Exits non-zero when any executed check fails.
#

set -u

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT_DIR}" || exit 1

PASS_COUNT=0
FAIL_COUNT=0
SKIP_COUNT=0

pass() {
    PASS_COUNT=$((PASS_COUNT + 1))
    printf '\033[1;32m[PASS]\033[0m %s\n' "$1"
}

fail() {
    FAIL_COUNT=$((FAIL_COUNT + 1))
    printf '\033[1;31m[FAIL]\033[0m %s\n' "$1"
}

skip() {
    SKIP_COUNT=$((SKIP_COUNT + 1))
    printf '\033[1;33m[SKIP]\033[0m %s\n' "$1"
}

run() {
    local name="$1"
    shift
    echo ""
    echo "==> ${name}"
    if "$@"; then
        pass "${name}"
    else
        fail "${name}"
    fi
}

run_in_dir() {
    local name="$1"
    local dir="$2"
    shift 2
    echo ""
    echo "==> ${name}"
    if (cd "${dir}" && "$@"); then
        pass "${name}"
    else
        fail "${name}"
    fi
}

check_go_format() {
    local module="$1"
    local unformatted
    unformatted="$(cd "${module}" && gofmt -l .)" || return 1
    if [ -n "${unformatted}" ]; then
        echo "Unformatted files:"
        echo "${unformatted}"
        return 1
    fi
    return 0
}

run_go_tests() {
    local module="$1"
    local min_coverage="$2"
    local profile
    profile="$(mktemp "${TMPDIR:-/tmp}/apsu-${module}-coverage.XXXXXX")"

    echo ""
    echo "==> Go (${module}) tests (race + coverage)"
    if (cd "${module}" && go test -race -coverprofile="${profile}" ./...); then
        pass "Go (${module}) tests (race)"
    else
        fail "Go (${module}) tests (race)"
        rm -f "${profile}"
        return
    fi

    local total
    total="$(cd "${module}" && go tool cover -func="${profile}" | awk '/^total:/ {gsub("%", "", $3); print $3}')"
    echo "Go (${module}) coverage: ${total}% (minimum ${min_coverage}%)"
    if awk -v total="${total}" -v min="${min_coverage}" 'BEGIN { exit !(total + 0 >= min + 0) }'; then
        pass "Go (${module}) coverage >= ${min_coverage}%"
    else
        fail "Go (${module}) coverage >= ${min_coverage}%"
    fi
    rm -f "${profile}"
}

# shellcheck disable=SC2317,SC2329
check_shell_syntax() {
    local file
    for file in scripts/*.sh; do
        bash -n "${file}" || return 1
    done
}

echo "=================================================="
echo " Apsu automated checks"
echo "=================================================="

# 1. Language policy audit
if [ -x scripts/check_language.sh ]; then
    run "Language policy audit" ./scripts/check_language.sh
else
    skip "Language policy audit: scripts/check_language.sh is missing or not executable"
fi

# 2. Go core and CLI
if command -v go >/dev/null 2>&1; then
    for module in core cli; do
        echo ""
        echo "==> Go (${module}) gofmt"
        if check_go_format "${module}"; then
            pass "Go (${module}) gofmt"
        else
            fail "Go (${module}) gofmt"
        fi
        run_in_dir "Go (${module}) vet" "${module}" go vet ./...
        case "${module}" in
            core) min_coverage=80 ;;
            cli) min_coverage=65 ;;
            *) min_coverage=60 ;;
        esac
        run_go_tests "${module}" "${min_coverage}"
    done
else
    skip "Go core/cli checks: go is not installed"
fi

# 3. GNOME extension helpers and syntax
if command -v node >/dev/null 2>&1; then
    run "GNOME extension syntax (extension.js)" node --check gnome-extension/extension.js
    run "GNOME extension syntax (helpers.js)" node --check gnome-extension/helpers.js
    run "GNOME extension helper tests + coverage" node \
        --experimental-test-coverage \
        --test-coverage-lines=70 \
        --test-coverage-functions=70 \
        --test-coverage-branches=60 \
        --test tests/gnome-extension/helpers.test.mjs
else
    skip "GNOME extension checks: node is not installed"
fi

# 4. Android unit tests and debug build
if ! command -v java >/dev/null 2>&1; then
    skip "Android unit tests/build: Java is not installed"
elif [ ! -x android/gradlew ]; then
    skip "Android unit tests/build: android/gradlew is missing or not executable"
else
    android_sdk="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-}}"
    if [ -z "${android_sdk}" ] || [ ! -d "${android_sdk}" ]; then
        for candidate in \
            "${HOME}/Android/Sdk" \
            "/opt/android-sdk" \
            "/usr/lib/android-sdk" \
            "/usr/local/lib/android/sdk"
        do
            if [ -d "${candidate}" ]; then
                android_sdk="${candidate}"
                break
            fi
        done
    fi

    if [ -z "${android_sdk}" ] || [ ! -d "${android_sdk}" ]; then
        skip "Android unit tests/build: Android SDK is not installed (set ANDROID_HOME)"
    else
        echo ""
        echo "==> Android unit tests + debug build + JaCoCo (SDK: ${android_sdk})"
        if (cd android && ANDROID_HOME="${android_sdk}" ANDROID_SDK_ROOT="${android_sdk}" \
            ./gradlew testDebugUnitTest assembleDebug createDebugUnitTestCoverageReport --console=plain); then
            pass "Android unit tests + debug build + JaCoCo"
            report="android/app/build/reports/coverage/test/debug/report.xml"
            if [ -f "${report}" ]; then
                line_counter="$(grep -o '<counter type="LINE" missed="[0-9]*" covered="[0-9]*"/>' "${report}" | tail -1)"
                missed="$(echo "${line_counter}" | sed -E 's/.*missed="([0-9]+)".*/\1/')"
                covered="$(echo "${line_counter}" | sed -E 's/.*covered="([0-9]+)".*/\1/')"
                total=$((missed + covered))
                percent=$((total > 0 ? covered * 100 / total : 0))
                echo "Android line coverage: ${percent}% (minimum 10%)"
                if [ "${percent}" -ge 10 ]; then
                    pass "Android coverage >= 10%"
                else
                    fail "Android coverage >= 10%"
                fi
            else
                fail "Android coverage report missing"
            fi
        else
            fail "Android unit tests + debug build + JaCoCo"
        fi
    fi
fi

# 5. Shell scripts
if command -v shellcheck >/dev/null 2>&1; then
    run "Shell scripts (shellcheck)" shellcheck scripts/*.sh
else
    skip "Shell scripts (shellcheck): shellcheck is not installed"
fi

if command -v bats >/dev/null 2>&1 && [ -d tests/scripts ]; then
    run "Shell script tests (Bats)" bats tests/scripts
else
    skip "Shell script tests (Bats): bats is not installed or tests/scripts is missing"
fi

run "Shell scripts syntax (bash -n)" check_shell_syntax

echo ""
echo "=================================================="
printf ' Summary: %d passed, %d failed, %d skipped\n' "${PASS_COUNT}" "${FAIL_COUNT}" "${SKIP_COUNT}"
echo "=================================================="

if [ "${FAIL_COUNT}" -ne 0 ]; then
    exit 1
fi
exit 0
