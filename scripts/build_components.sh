#!/usr/bin/env bash
#
# build_components.sh - Build and install selected Apsu components
#
# Usage:
#   ./scripts/build_components.sh [components...] [options]
#   ./scripts/build_components.sh                 # interactive selection
#
# Components:
#   cli             Linux CLI binary (~/.local/bin/apsu)
#   service         systemd user daemon (installs cli too)
#   extension       GNOME Shell extension
#   android-native  Android native core (libapsuserver.so via Docker)
#   android         Android APK (builds android-native when its ABI is missing)
#

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
INSTALL_LINUX="${ROOT_DIR}/scripts/install_linux.sh"
BUILD_NATIVE="${ROOT_DIR}/scripts/build_android_native.sh"

COMPONENTS=(cli service extension android-native android)
declare -A SELECTED=()
ABI="arm64"
ANDROID_VARIANT="auto"
INSTALL_APK=0

print_info() {
    echo -e "\033[1;34m[INFO]\033[0m $1"
}

print_success() {
    echo -e "\033[1;32m[SUCCESS]\033[0m $1"
}

print_warn() {
    echo -e "\033[1;33m[WARNING]\033[0m $1"
}

print_error() {
    echo -e "\033[1;31m[ERROR]\033[0m $1"
}

die() {
    print_error "$1"
    exit 1
}

describe_component() {
    case "$1" in
        cli)            echo "Build and install the Linux CLI binary" ;;
        service)        echo "Install and restart the systemd user daemon (installs cli too)" ;;
        extension)      echo "Install the GNOME Shell extension" ;;
        android-native) echo "Build the Android native core for selected ABI(s) (Docker)" ;;
        android)        echo "Build the Android APK (builds android-native if its ABI is missing)" ;;
        *)              echo "Unknown component" ;;
    esac
}

list_components() {
    local index component
    echo "Components:"
    for index in "${!COMPONENTS[@]}"; do
        component="${COMPONENTS[$index]}"
        printf '  %d) %-15s %s\n' "$((index + 1))" "${component}" "$(describe_component "${component}")"
    done
}

usage() {
    cat <<EOF
Usage: $0 [components...] [options]

Build and install selected Apsu components. With no component arguments, the
script asks for an interactive selection.

Components:
  cli             Build and install the Linux CLI binary (~/.local/bin/apsu)
  service         Install and restart the systemd user daemon (installs cli too)
  extension       Install the GNOME Shell extension
  android-native  Build the Android native core via Docker
  android         Build the Android APK (adds android-native if its ABI is missing)

Options:
  --components LIST       Comma- or space-separated component names
  --android-abi ABI       arm64 (default), arm, x86_64, or all
  --android-variant V     auto (default), debug, or release
  --install-apk           Install the built APK to a connected device via adb
  --list                  List available components and exit
  --help                  Show this help and exit

Examples:
  $0
  $0 service extension
  $0 --components cli,extension
  $0 android --android-variant release --install-apk
  $0 extension
EOF
}

add_component() {
    case "$1" in
        cli|service|extension|android-native|android)
            SELECTED["$1"]=1
            ;;
        *)
            die "Unknown component: $1 (run --list to see available components)"
            ;;
    esac
}

parse_component_list() {
    local list="$1" item
    local items=()
    list="${list//,/ }"
    read -r -a items <<< "${list}"
    for item in "${items[@]}"; do
        [ -n "${item}" ] || continue
        add_component "${item}"
    done
}

interactive_select() {
    if [ ! -t 0 ]; then
        die "No components selected and stdin is not interactive. Pass component names or use --components."
    fi

    echo "Select Apsu components to build and install:"
    local index component
    for index in "${!COMPONENTS[@]}"; do
        component="${COMPONENTS[$index]}"
        printf '  %d) %-15s %s\n' "$((index + 1))" "${component}" "$(describe_component "${component}")"
    done
    echo "  all) Select every component"
    echo ""

    local answer
    if ! read -rp "Numbers or names, comma/space separated ('all' for everything): " answer; then
        echo ""
        die "Selection aborted."
    fi

    local tokens=()
    answer="${answer//,/ }"
    read -r -a tokens <<< "${answer}"
    if [ ${#tokens[@]} -eq 0 ]; then
        echo "No components selected. Nothing to do."
        exit 0
    fi

    local token
    for token in "${tokens[@]}"; do
        case "${token}" in
            all)
                for component in "${COMPONENTS[@]}"; do
                    SELECTED["${component}"]=1
                done
                ;;
            *)
                if [[ "${token}" =~ ^[0-9]+$ ]]; then
                    if (( token >= 1 && token <= ${#COMPONENTS[@]} )); then
                        add_component "${COMPONENTS[$((token - 1))]}"
                    else
                        die "Component number out of range: ${token}"
                    fi
                else
                    add_component "${token}"
                fi
                ;;
        esac
    done
}

native_libs_present() {
    local dirs=()
    case "${ABI}" in
        arm64)  dirs=(arm64-v8a) ;;
        arm)    dirs=(armeabi-v7a) ;;
        x86_64) dirs=(x86_64) ;;
        all)    dirs=(arm64-v8a armeabi-v7a x86_64) ;;
    esac

    local dir
    for dir in "${dirs[@]}"; do
        if [ ! -f "${ROOT_DIR}/android/app/src/main/jniLibs/${dir}/libapsuserver.so" ]; then
            return 1
        fi
    done
    return 0
}

release_signing_configured() {
    local properties="${HOME}/.gradle/apsu-signing.properties"
    local store_file="${APSU_KEYSTORE_FILE:-}"
    local store_password="${APSU_KEYSTORE_PASSWORD:-}"
    local key_alias="${APSU_KEY_ALIAS:-}"
    if [ -f "${properties}" ]; then
        [ -n "${store_file}" ] || store_file="$(sed -n 's/^APSU_KEYSTORE_FILE=//p' "${properties}" | tail -n 1 | tr -d '\r')"
        [ -n "${store_password}" ] || store_password="$(sed -n 's/^APSU_KEYSTORE_PASSWORD=//p' "${properties}" | tail -n 1 | tr -d '\r')"
        [ -n "${key_alias}" ] || key_alias="$(sed -n 's/^APSU_KEY_ALIAS=//p' "${properties}" | tail -n 1 | tr -d '\r')"
    fi

    [ -n "${store_file}" ] || return 1
    [ -n "${store_password}" ] || return 1
    [ -n "${key_alias}" ] || return 1

    if [[ "${store_file}" != /* ]]; then
        store_file="${ROOT_DIR}/android/app/${store_file}"
    fi
    [ -f "${store_file}" ]
}

ensure_java() {
    if command -v java >/dev/null 2>&1; then
        return 0
    fi

    local candidate
    for candidate in \
        "${HOME}/android-studio/jbr" \
        "/opt/android-studio/jbr" \
        "/usr/local/android-studio/jbr" \
        "${HOME}/.local/share/JetBrains/Toolbox/apps/android-studio/jbr" \
        "/snap/android-studio/current/jbr"
    do
        if [ -x "${candidate}/bin/java" ]; then
            export JAVA_HOME="${candidate}"
            export PATH="${JAVA_HOME}/bin:${PATH}"
            print_info "Auto-detected JAVA_HOME: ${JAVA_HOME}"
            return 0
        fi
    done

    die "Java is not installed and no Android Studio runtime was found."
}

run_linux_components() {
    local selected_linux=()
    local component
    for component in cli service extension; do
        if [ -n "${SELECTED[${component}]:-}" ]; then
            selected_linux+=("${component}")
        fi
    done

    if [ ${#selected_linux[@]} -eq 0 ]; then
        return 0
    fi

    echo ""
    echo "==> Linux desktop components: ${selected_linux[*]}"
    "${INSTALL_LINUX}" install "${selected_linux[@]}"
}

run_android_native() {
    if [ -z "${SELECTED[android-native]:-}" ]; then
        return 0
    fi

    if ! command -v docker >/dev/null 2>&1; then
        die "Docker is required to build the Android native core."
    fi

    echo ""
    echo "==> Building Android native core (${ABI})"
    "${BUILD_NATIVE}" "${ABI}"
}

run_android_apk() {
    if [ -z "${SELECTED[android]:-}" ]; then
        return 0
    fi

    if [ ! -x "${ROOT_DIR}/android/gradlew" ]; then
        die "Android Gradle wrapper not found at ${ROOT_DIR}/android/gradlew."
    fi
    ensure_java

    local variant="${ANDROID_VARIANT}"
    if [ "${variant}" = "auto" ]; then
        if release_signing_configured; then
            variant="release"
        else
            variant="debug"
            print_warn "Release signing is not configured in ~/.gradle/apsu-signing.properties or APSU_KEYSTORE_* environment variables; building a debug APK."
        fi
    fi

    if [ "${variant}" = "release" ] && ! release_signing_configured; then
        die "Release signing is not configured in ~/.gradle/apsu-signing.properties or APSU_KEYSTORE_* environment variables (or the keystore is missing). Use --android-variant debug or auto."
    fi

    local task apk_path
    case "${variant}" in
        debug)
            task="assembleDebug"
            apk_path="${ROOT_DIR}/android/app/build/outputs/apk/debug/app-debug.apk"
            ;;
        release)
            task="assembleRelease"
            apk_path="${ROOT_DIR}/android/app/build/outputs/apk/release/app-release.apk"
            ;;
    esac

    echo ""
    echo "==> Building Android ${variant} APK"
    local gradle_args=("${task}")
    if [ "${variant}" = "release" ]; then
        gradle_args+=("-PrequireNativeLibraries=true")
    fi
    (cd "${ROOT_DIR}/android" && ./gradlew "${gradle_args[@]}" --console=plain)

    if [ ! -f "${apk_path}" ]; then
        die "Android build finished but the APK was not found at ${apk_path}."
    fi

    if [ "${INSTALL_APK}" -eq 1 ]; then
        if ! command -v adb >/dev/null 2>&1; then
            die "adb is required to install the APK. The built APK remains at ${apk_path}."
        fi
        echo ""
        echo "==> Installing APK on the connected Android device via adb"
        adb install -r "${apk_path}"
    fi

    print_success "Android ${variant} APK: ${apk_path}"
}

while [ $# -gt 0 ]; do
    case "$1" in
        --help|-h)
            usage
            exit 0
            ;;
        --list)
            list_components
            exit 0
            ;;
        --components)
            [ $# -ge 2 ] || die "The --components option requires a value."
            parse_component_list "$2"
            shift 2
            ;;
        --components=*)
            parse_component_list "${1#*=}"
            shift
            ;;
        --android-abi)
            [ $# -ge 2 ] || die "The --android-abi option requires a value."
            ABI="$2"
            shift 2
            ;;
        --android-abi=*)
            ABI="${1#*=}"
            shift
            ;;
        --android-variant)
            [ $# -ge 2 ] || die "The --android-variant option requires a value."
            ANDROID_VARIANT="$2"
            shift 2
            ;;
        --android-variant=*)
            ANDROID_VARIANT="${1#*=}"
            shift
            ;;
        --install-apk)
            INSTALL_APK=1
            shift
            ;;
        --)
            shift
            while [ $# -gt 0 ]; do
                parse_component_list "$1"
                shift
            done
            ;;
        -*)
            die "Unknown option: $1"
            ;;
        *)
            parse_component_list "$1"
            shift
            ;;
    esac
done

case "${ABI}" in
    arm64|arm|x86_64|all) ;;
    *) die "Unsupported Android ABI: ${ABI} (use arm64, arm, x86_64, or all)" ;;
esac

case "${ANDROID_VARIANT}" in
    auto|debug|release) ;;
    *) die "Unsupported Android variant: ${ANDROID_VARIANT} (use auto, debug, or release)" ;;
esac

if [ ${#SELECTED[@]} -eq 0 ]; then
    interactive_select
fi

if [ "${INSTALL_APK}" -eq 1 ] && [ -z "${SELECTED[android]:-}" ]; then
    die "The --install-apk option requires the android component."
fi

if [[ -n "${SELECTED[service]:-}" && -z "${SELECTED[cli]:-}" ]]; then
    SELECTED[cli]=1
    print_info "The service component requires the CLI binary; adding cli."
fi

if [[ -n "${SELECTED[android]:-}" && -z "${SELECTED[android-native]:-}" ]] && ! native_libs_present; then
    SELECTED[android-native]=1
    print_info "Android native libraries for ABI ${ABI} are missing; adding android-native."
fi

SELECTED_ORDER=()
for component in "${COMPONENTS[@]}"; do
    if [ -n "${SELECTED[${component}]:-}" ]; then
        SELECTED_ORDER+=("${component}")
    fi
done

if [ ${#SELECTED_ORDER[@]} -eq 0 ]; then
    die "No components selected."
fi

echo ""
echo "=========================================================="
echo " Apsu component build and install"
echo "=========================================================="
for component in "${SELECTED_ORDER[@]}"; do
    printf '  %-15s %s\n' "${component}" "$(describe_component "${component}")"
done
echo "=========================================================="

run_linux_components
run_android_native
run_android_apk

echo ""
echo "=========================================================="
print_success "Selected components completed: ${SELECTED_ORDER[*]}"
echo "=========================================================="
