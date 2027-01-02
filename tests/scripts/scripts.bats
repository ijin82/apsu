#!/usr/bin/env bats

@test "language policy audit passes on the repository" {
    run ./scripts/check_language.sh
    [ "$status" -eq 0 ]
}

@test "extension package includes helpers.js and the D-Bus interface XML" {
    tmpdir="$(mktemp -d)"
    run ./scripts/package_gnome_extension.sh "$tmpdir"
    [ "$status" -eq 0 ]
    zip_path="$tmpdir/apsu@ijin82.github.com.shell-extension.zip"
    [ -f "$zip_path" ]
    run unzip -l "$zip_path"
    [ "$status" -eq 0 ]
    [[ "$output" == *"helpers.js"* ]]
    [[ "$output" == *"org.apsu.Daemon.xml"* ]]
    if command -v msgfmt >/dev/null 2>&1; then
        [[ "$output" == *"apsu.mo"* ]]
    fi
    rm -rf "$tmpdir"
}

@test "build script lists selectable components" {
    run ./scripts/build_components.sh --list
    [ "$status" -eq 0 ]
    [[ "$output" == *"cli"* ]]
    [[ "$output" == *"service"* ]]
    [[ "$output" == *"extension"* ]]
    [[ "$output" == *"android-native"* ]]
    [[ "$output" == *"android"* ]]
}

@test "build script rejects unknown components" {
    run ./scripts/build_components.sh unknown-component
    [ "$status" -ne 0 ]
    [[ "$output" == *"Unknown component"* ]]
}

@test "build script requires an explicit selection without a terminal" {
    run ./scripts/build_components.sh </dev/null
    [ "$status" -ne 0 ]
    [[ "$output" == *"not interactive"* ]]
}

@test "install_linux.sh installs only the extension when selected" {
    tmpdir="$(mktemp -d)"
    mkdir -p "$tmpdir/home" "$tmpdir/bin"
    printf '#!/usr/bin/env bash\nexit 0\n' > "$tmpdir/bin/gnome-extensions"
    printf '#!/usr/bin/env bash\nexit 0\n' > "$tmpdir/bin/gdbus"
    chmod +x "$tmpdir/bin/gnome-extensions" "$tmpdir/bin/gdbus"

    run env HOME="$tmpdir/home" PATH="$tmpdir/bin:$PATH" \
        ./scripts/install_linux.sh install extension
    [ "$status" -eq 0 ]
    [ -f "$tmpdir/home/.local/share/gnome-shell/extensions/apsu@ijin82.github.com/metadata.json" ]
    [ ! -e "$tmpdir/home/.local/bin/apsu" ]
    [ ! -e "$tmpdir/home/.config/systemd/user/apsu.service" ]

    rm -rf "$tmpdir"
}
