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

@test "full release replaces dist and standalone extension preserves the bundle" {
    repo="$BATS_TEST_TMPDIR/repo"
    mkdir -p "$repo/scripts" "$repo/cli" "$repo/android/app/build/outputs/apk/debug" \
        "$repo/dist/old-directory" "$repo/bin" "$repo/home"
    cp scripts/{build_release,package_gnome_extension,build_gnome_translations,install_linux}.sh "$repo/scripts/"
    cp -R gnome-extension "$repo/gnome-extension"
    touch "$repo/dist/old.zip" "$repo/dist/.old" "$repo/dist/old-directory/file"
    touch "$repo/outside-dist"
    printf '#!/usr/bin/env bash\nprintf "fake binary" > apsu\n' > "$repo/bin/go"
    printf '#!/usr/bin/env bash\nexit 0\n' > "$repo/scripts/build_android_native.sh"
    printf '#!/usr/bin/env bash\ntouch app/build/outputs/apk/debug/app-debug.apk\n' > "$repo/android/gradlew"
    chmod +x "$repo/bin/go" "$repo/scripts/build_android_native.sh" "$repo/android/gradlew"

    run env -u APSU_KEYSTORE_FILE -u APSU_KEYSTORE_PASSWORD -u APSU_KEY_ALIAS \
        HOME="$repo/home" PATH="$repo/bin:$PATH" "$repo/scripts/build_release.sh" 1.2.3
    [ "$status" -eq 0 ]
    bundle="$repo/dist/apsu-v1.2.3-linux-android.zip"
    extension="$repo/dist/apsu@ijin82.github.com.shell-extension.zip"
    [ -f "$bundle" ]
    [ -f "$extension" ]
    [ ! -e "$repo/dist/old-directory" ]
    [ ! -e "$repo/dist/old.zip" ]
    [ ! -e "$repo/dist/.old" ]
    [ ! -e "$repo/dist/apsu-v1.2.3" ]
    [ -f "$repo/outside-dist" ]
    [ ! -e "$repo/apsu-v1.2.3-linux-android.zip" ]
    run unzip -t "$bundle"
    [ "$status" -eq 0 ]

    run "$repo/scripts/package_gnome_extension.sh"
    [ "$status" -eq 0 ]
    [ -f "$bundle" ]
    [ -f "$extension" ]
    [ ! -e "$repo/apsu@ijin82.github.com.shell-extension.zip" ]
}

@test "release rejects invalid versions and symlinked dist" {
    repo="$BATS_TEST_TMPDIR/repo"
    mkdir -p "$repo/scripts" "$BATS_TEST_TMPDIR/outside"
    cp scripts/build_release.sh "$repo/scripts/"
    ln -s "$BATS_TEST_TMPDIR/outside" "$repo/dist"
    touch "$BATS_TEST_TMPDIR/outside/keep"
    run "$repo/scripts/build_release.sh" '../invalid'
    [ "$status" -ne 0 ]
    [[ "$output" == *"Invalid release version"* ]]
    run "$repo/scripts/build_release.sh" 1.2.3
    [ "$status" -ne 0 ]
    [[ "$output" == *"Refusing to clean a symbolic link"* ]]
    [ -f "$BATS_TEST_TMPDIR/outside/keep" ]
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
