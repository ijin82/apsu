#!/usr/bin/env bash
#
# install_linux.sh - Installer & uninstaller for Apsu Linux Desktop components
# Installs:
#   1. CLI binary (~/.local/bin/apsu)
#   2. Systemd user service (~/.config/systemd/user/apsu.service)
#   3. GNOME Shell extension (~/.local/share/gnome-shell/extensions/apsu@ijin82.github.com)
#
# Usage:
#   install_linux.sh install [cli] [service] [extension]
#   install_linux.sh uninstall [cli] [service] [extension]
#
# With no component arguments, all three components are selected. The service
# component also installs the CLI binary because the systemd user unit starts it.
#

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# Check if running from within scripts/ directory of repo or directly from package root
if [ -d "${SCRIPT_DIR}/../gnome-extension" ]; then
    ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
else
    ROOT_DIR="${SCRIPT_DIR}"
fi

BIN_DIR="${HOME}/.local/bin"
SYSTEMD_DIR="${HOME}/.config/systemd/user"
EXT_UUID="apsu@ijin82.github.com"
EXT_DIR="${HOME}/.local/share/gnome-shell/extensions/${EXT_UUID}"
# Legacy UUID used by older releases; remove it to avoid two Apsu indicators.
LEGACY_EXT_UUID="apsu@ijin.github.io"
LEGACY_EXT_DIR="${HOME}/.local/share/gnome-shell/extensions/${LEGACY_EXT_UUID}"

COMPONENTS=(cli service extension)
declare -A SELECTED=()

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

usage() {
    cat <<EOF
Usage: $0 {install|uninstall} [components...]

Components:
  cli        Build and install the apsu CLI binary (~/.local/bin/apsu)
  service    Install and restart the systemd user service (installs cli too)
  extension  Install the GNOME Shell extension

With no component arguments, all components are selected. Comma-separated
component lists are also accepted.

Examples:
  $0 install
  $0 install extension
  $0 install cli extension
  $0 uninstall service
EOF
}

add_component() {
    case "$1" in
        cli|service|extension)
            SELECTED["$1"]=1
            ;;
        *)
            print_error "Unknown component: $1"
            usage
            exit 1
            ;;
    esac
}

parse_component_args() {
    local arg part
    local parts=()
    for arg in "$@"; do
        arg="${arg//,/ }"
        read -r -a parts <<< "${arg}"
        for part in "${parts[@]}"; do
            [ -n "${part}" ] || continue
            add_component "${part}"
        done
    done
}

select_all_components() {
    local component
    for component in "${COMPONENTS[@]}"; do
        SELECTED["${component}"]=1
    done
}

install_cli() {
    # Install CLI binary: build from source when in the repository, otherwise
    # use a pre-built binary from the release package.
    mkdir -p "${BIN_DIR}"
    if [ -f "${ROOT_DIR}/cli/go.mod" ] && command -v go >/dev/null 2>&1; then
        print_info "Building CLI binary from source (${ROOT_DIR}/cli)..."
        (cd "${ROOT_DIR}/cli" && go build -ldflags="-s -w" -o "${BIN_DIR}/apsu" ./cmd/apsu)
    elif [ -f "${ROOT_DIR}/apsu" ]; then
        print_info "Installing pre-built CLI binary from package..."
        install -m 755 "${ROOT_DIR}/apsu" "${BIN_DIR}/apsu"
    elif [ -f "${ROOT_DIR}/cli/apsu" ]; then
        print_info "Installing pre-built CLI binary from cli/apsu..."
        install -m 755 "${ROOT_DIR}/cli/apsu" "${BIN_DIR}/apsu"
    else
        print_error "apsu binary not found and cannot compile. Please ensure 'apsu' exists or Go is installed."
        exit 1
    fi
    print_success "CLI binary installed to ${BIN_DIR}/apsu"

    # Ensure ~/.local/bin is in PATH notice
    if [[ ":$PATH:" != *":${BIN_DIR}:"* ]]; then
        print_warn "${BIN_DIR} is not in your PATH. You may want to add 'export PATH=\"\$HOME/.local/bin:\$PATH\"' to your ~/.bashrc or ~/.profile."
    fi
}

install_service() {
    if [ ! -x "${BIN_DIR}/apsu" ]; then
        print_error "CLI binary not found at ${BIN_DIR}/apsu; the service component requires it."
        exit 1
    fi

    print_info "Configuring systemd user service..."
    mkdir -p "${SYSTEMD_DIR}"
    cat <<SYSTEMD_EOF > "${SYSTEMD_DIR}/apsu.service"
[Unit]
Description=Apsu Background D-Bus Daemon
After=network.target

[Service]
Type=simple
ExecStart=%h/.local/bin/apsu daemon
Restart=on-failure
RestartSec=3

[Install]
WantedBy=default.target
SYSTEMD_EOF

    systemctl --user daemon-reload
    systemctl --user enable apsu.service
    systemctl --user restart apsu.service
    print_success "Systemd user service enabled and started (apsu.service)"
}

install_extension() {
    if [ -d "${LEGACY_EXT_DIR}" ]; then
        if command -v gnome-extensions >/dev/null 2>&1; then
            gnome-extensions disable "${LEGACY_EXT_UUID}" 2>/dev/null || true
        fi
        rm -rf "${LEGACY_EXT_DIR}"
        print_info "Removed legacy GNOME extension (${LEGACY_EXT_UUID})"
    fi

    print_info "Installing GNOME Shell extension (${EXT_UUID})..."
    rm -rf "${EXT_DIR}"
    mkdir -p "${EXT_DIR}"
    cp -R "${ROOT_DIR}/gnome-extension/"* "${EXT_DIR}/"
    if [ -x "${ROOT_DIR}/scripts/build_gnome_translations.sh" ]; then
        "${ROOT_DIR}/scripts/build_gnome_translations.sh" "${EXT_DIR}" || true
    fi
    print_success "GNOME extension files copied to ${EXT_DIR}"

    # Enable/reload the extension when the Shell already knows this UUID.
    if command -v gnome-extensions >/dev/null 2>&1; then
        if gnome-extensions info "${EXT_UUID}" >/dev/null 2>&1; then
            if command -v gdbus >/dev/null 2>&1 && \
                gdbus call --session \
                    --dest org.gnome.Shell.Extensions \
                    --object-path /org/gnome/Shell/Extensions \
                    --method org.gnome.Shell.Extensions.ReloadExtension "${EXT_UUID}" \
                    >/dev/null 2>&1; then
                print_success "GNOME extension reloaded (${EXT_UUID})"
            else
                gnome-extensions disable "${EXT_UUID}" 2>/dev/null || true
                gnome-extensions enable "${EXT_UUID}" 2>/dev/null || true
                print_info "GNOME extension re-enabled (${EXT_UUID})"
            fi
        else
            # First-time installation of this UUID: Shell learns it on session start.
            gnome-extensions enable "${EXT_UUID}" 2>/dev/null || true
        fi
    fi
}

install_components() {
    print_info "Starting Apsu desktop installation..."

    if [[ -n "${SELECTED[service]:-}" && -z "${SELECTED[cli]:-}" ]]; then
        SELECTED[cli]=1
        print_info "The service component requires the CLI binary; adding cli."
    fi

    if [[ -n "${SELECTED[cli]:-}" ]]; then
        install_cli
    fi
    if [[ -n "${SELECTED[service]:-}" ]]; then
        install_service
    fi
    if [[ -n "${SELECTED[extension]:-}" ]]; then
        install_extension
    fi

    echo ""
    echo "======================================================================"
    print_success "Installation completed successfully!"
    echo "======================================================================"
    echo ""

    if [[ -n "${SELECTED[service]:-}" ]]; then
        echo "  Check daemon status anytime via:"
        echo "    systemctl --user status apsu.service"
        echo "    apsu status"
        echo ""
    fi

    if [[ -n "${SELECTED[extension]:-}" ]]; then
        print_warn "IMPORTANT GNOME SHELL NOTICE:"
        echo "  On first installation, GNOME Shell discovers the new extension only"
        echo "  during session startup. To activate the top bar icon and Quick Settings"
        echo "  toggle:"
        echo "    1. Log out of your desktop session and log back in (Logout / Login)."
        echo "    2. Or on X11, press Alt+F2, type 'r', and press Enter."
        echo "  Later updates are reloaded automatically when the Shell knows the UUID;"
        echo "  log out/in only if the extension does not pick up the changes."
        echo ""
    fi
}

uninstall_components() {
    print_info "Starting Apsu desktop uninstallation..."

    if [[ -n "${SELECTED[service]:-}" ]]; then
        if systemctl --user is-active --quiet apsu.service 2>/dev/null; then
            print_info "Stopping systemd user service..."
            systemctl --user stop apsu.service || true
        fi
        if [ -f "${SYSTEMD_DIR}/apsu.service" ]; then
            print_info "Disabling and removing systemd user service..."
            systemctl --user disable apsu.service 2>/dev/null || true
            rm -f "${SYSTEMD_DIR}/apsu.service"
            systemctl --user daemon-reload
            print_success "Systemd user service removed"
        fi
    fi

    if [[ -n "${SELECTED[extension]:-}" ]]; then
        if command -v gnome-extensions >/dev/null 2>&1; then
            gnome-extensions disable "${EXT_UUID}" 2>/dev/null || true
            gnome-extensions disable "${LEGACY_EXT_UUID}" 2>/dev/null || true
        fi
        if [ -d "${EXT_DIR}" ]; then
            print_info "Removing GNOME Shell extension..."
            rm -rf "${EXT_DIR}"
            print_success "GNOME extension directory removed"
        fi
        if [ -d "${LEGACY_EXT_DIR}" ]; then
            print_info "Removing legacy GNOME extension..."
            rm -rf "${LEGACY_EXT_DIR}"
            print_success "Legacy GNOME extension directory removed"
        fi
    fi

    if [[ -n "${SELECTED[cli]:-}" ]]; then
        if [ -f "${BIN_DIR}/apsu" ]; then
            print_info "Removing binary ${BIN_DIR}/apsu..."
            rm -f "${BIN_DIR}/apsu"
            print_success "CLI binary removed"
        fi
    fi

    echo ""
    echo "======================================================================"
    print_success "Uninstallation completed!"
    echo "======================================================================"
    if [[ -n "${SELECTED[extension]:-}" ]]; then
        print_warn "Log out and log back in to fully unload the extension from GNOME Shell."
    fi
    echo ""
}

ACTION="${1:-}"
if [ -z "${ACTION}" ]; then
    usage
    exit 1
fi
shift

case "${ACTION}" in
    install|uninstall)
        ;;
    -h|--help)
        usage
        exit 0
        ;;
    *)
        print_error "Unknown command: ${ACTION}"
        usage
        exit 1
        ;;
esac

if [ $# -eq 0 ]; then
    select_all_components
else
    parse_component_args "$@"
fi

if [ ${#SELECTED[@]} -eq 0 ]; then
    print_error "No components selected."
    usage
    exit 1
fi

case "${ACTION}" in
    install)
        install_components
        ;;
    uninstall)
        uninstall_components
        ;;
esac
