#!/usr/bin/env bash
#
# build_release.sh - Build and package Apsu release bundle
# Usage:
#   ./scripts/build_release.sh [version]
#
# If version is omitted, the script prompts interactively (e.g. 1.0.2).
# Release versioning (D5, confirmed 2027-01-02):
# - The CLI and Android versionName share one release version (current: 1.6.0).
# - The Android versionCode is a monotonic integer (current: 2) set manually in
#   android/app/build.gradle.kts and bumped with each Android release.
# - The GNOME extension version is a monotonic integer (current: 2) in
#   gnome-extension/metadata.json and is bumped with each extension release.
# - Tags are v<version>; both release archives are written to a fresh dist/.
#
set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

# Auto-detect JAVA_HOME if unset or java not found in PATH
if [ -z "${JAVA_HOME}" ] || ! command -v java >/dev/null 2>&1; then
    for candidate in \
        "${HOME}/android-studio/jbr" \
        "/opt/android-studio/jbr" \
        "/usr/local/android-studio/jbr" \
        "${HOME}/.local/share/JetBrains/Toolbox/apps/android-studio/jbr" \
        "/snap/android-studio/current/jbr"
    do
        if [ -d "${candidate}" ] && [ -x "${candidate}/bin/java" ]; then
            export JAVA_HOME="${candidate}"
            export PATH="${JAVA_HOME}/bin:${PATH}"
            echo "==> Auto-detected JAVA_HOME: ${JAVA_HOME}"
            break
        fi
    done
fi

# Ask for version if not provided as first argument
VERSION="$1"
if [ -z "${VERSION}" ]; then
    read -rp "Enter release version to create (e.g. 1.0.2): " VERSION
fi

# Strip any leading 'v' for standard formatting, then prefix with 'v' for tags
CLEAN_VERSION="${VERSION#v}"
if [[ ! "${CLEAN_VERSION}" =~ ^[0-9]+\.[0-9]+\.[0-9]+([-.][0-9A-Za-z.-]+)?$ ]]; then
    echo "ERROR: Invalid release version: ${VERSION}" >&2
    exit 1
fi
TAG_NAME="v${CLEAN_VERSION}"
PACKAGE_NAME="apsu-${TAG_NAME}"
ZIP_NAME="${PACKAGE_NAME}-linux-android.zip"
DIST_DIR="${ROOT_DIR}/dist"
STAGING_DIR="${DIST_DIR}/${PACKAGE_NAME}"

if [ -L "${DIST_DIR}" ]; then
    echo "ERROR: Refusing to clean a symbolic link: ${DIST_DIR}" >&2
    exit 1
fi

echo "=========================================================="
echo " Packaging Apsu Release ${TAG_NAME}"
echo "=========================================================="

# 1. Build Linux CLI binary
echo "[1/4] Compiling Linux CLI binary (version ${CLEAN_VERSION})..."
mkdir -p "${ROOT_DIR}/cli"
(cd "${ROOT_DIR}/cli" && go build -ldflags="-s -w -X main.Version=${CLEAN_VERSION}" -o apsu ./cmd/apsu)

# 2. Build Android native core (arm64-v8a) & APK
echo "[2/4] Building optimized Android arm64-v8a native core & APK..."
# Keep only arm64-v8a in jniLibs for release package
rm -rf "${ROOT_DIR}/android/app/src/main/jniLibs/armeabi-v7a" "${ROOT_DIR}/android/app/src/main/jniLibs/x86_64"
APSU_VERSION="${CLEAN_VERSION}" "${ROOT_DIR}/scripts/build_android_native.sh" arm64

echo "Compiling Android application (version ${CLEAN_VERSION})..."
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
    [ -n "${store_file}" ] && [ -n "${store_password}" ] && [ -n "${key_alias}" ] && [ -f "${store_file}" ]
}

if release_signing_configured; then
    echo "==> Detected release signing in ~/.gradle/apsu-signing.properties or APSU_KEYSTORE_* environment variables. Building signed Release APK..."
    (cd "${ROOT_DIR}/android" && ./gradlew assembleRelease -PappVersion="${CLEAN_VERSION}" -PrequireNativeLibraries=true)
    APK_PATH="${ROOT_DIR}/android/app/build/outputs/apk/release/app-release.apk"
else
    echo "==> Release signing not configured. Building Debug APK..."
    (cd "${ROOT_DIR}/android" && ./gradlew assembleDebug -PappVersion="${CLEAN_VERSION}" -PrequireNativeLibraries=true)
    APK_PATH="${ROOT_DIR}/android/app/build/outputs/apk/debug/app-debug.apk"
fi
if [ ! -f "${APK_PATH}" ]; then
    echo "ERROR: APK build failed or file not found at ${APK_PATH}" >&2
    exit 1
fi

# 3. Prepare a fresh distribution directory and stage the release
echo "[3/4] Assembling release payload..."
rm -rf "${DIST_DIR}"
mkdir -p "${STAGING_DIR}"
"${SCRIPT_DIR}/package_gnome_extension.sh" "${DIST_DIR}"

cp "${ROOT_DIR}/cli/apsu" "${STAGING_DIR}/apsu"
cp "${APK_PATH}" "${STAGING_DIR}/${PACKAGE_NAME}.apk"
cp -R "${ROOT_DIR}/gnome-extension" "${STAGING_DIR}/gnome-extension"
cp "${ROOT_DIR}/scripts/install_linux.sh" "${STAGING_DIR}/install.sh"
chmod +x "${STAGING_DIR}/install.sh" "${STAGING_DIR}/apsu"

# Create release README.md
cat << README_EOF > "${STAGING_DIR}/README.md"
# Apsu ${TAG_NAME}

Fast, local, and lightweight P2P file transfer and mounting between Android and Linux desktops.

## Package Contents

- \`${PACKAGE_NAME}.apk\`: Android application.
- \`apsu\`: Standalone Linux CLI binary (x86_64).
- \`gnome-extension/\`: GNOME Shell extension (\`apsu@ijin82.github.com\`) with Quick Settings toggle and top bar indicator.
- \`install.sh\`: Automated Linux installer and systemd user service setup.

---

## Quick Start

### 1. Android
Transfer \`${PACKAGE_NAME}.apk\` to your phone and install it. Allow storage and Wi-Fi permissions when prompted.
Configure your custom device name in the application settings if desired.

### 2. Linux Desktop
Run the automated installer:

\`\`\`bash
./install.sh install
\`\`\`

This installs:
- CLI binary into \`~/.local/bin/apsu\`
- Systemd user service \`apsu.service\` (\`systemctl --user status apsu.service\`)
- GNOME extension to \`~/.local/share/gnome-shell/extensions/apsu@ijin82.github.com/\`

**Note for GNOME Shell:**
Log out and log back in to reload GNOME Shell and activate the extension (or restart GNOME Shell if on X11 with \`Alt+F2\`, \`r\`, \`Enter\`).

### Uninstallation
To remove all Linux components:

\`\`\`bash
./install.sh uninstall
\`\`\`
README_EOF

# 4. Generate ZIP archive
echo "[4/4] Creating ZIP archive: ${ZIP_NAME}..."
(cd "${DIST_DIR}" && zip -q -r "${ZIP_NAME}" "${PACKAGE_NAME}")
rm -rf "${STAGING_DIR}"

echo ""
echo "=========================================================="
echo " SUCCESS: Release package created!"
echo " Location: ${DIST_DIR}"
ls -lh "${DIST_DIR}"/*.zip
echo "=========================================================="
echo "Tip: You can tag this release in git with:"
echo "  git tag -a ${TAG_NAME} -m \"Release ${TAG_NAME}\""
echo "=========================================================="
