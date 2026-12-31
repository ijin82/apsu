#!/usr/bin/env bats

@test "language policy audit passes on the repository" {
    run ./scripts/check_language.sh
    [ "$status" -eq 0 ]
}

@test "extension package includes helpers.js" {
    tmpdir="$(mktemp -d)"
    run ./scripts/package_gnome_extension.sh "$tmpdir"
    [ "$status" -eq 0 ]
    zip_path="$tmpdir/apsu@ijin82.github.com.shell-extension.zip"
    [ -f "$zip_path" ]
    run unzip -l "$zip_path"
    [ "$status" -eq 0 ]
    [[ "$output" == *"helpers.js"* ]]
    rm -rf "$tmpdir"
}
