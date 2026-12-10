#!/usr/bin/env bats
# Tests for scripts/lint-json-dup-keys.py.
#
# Run: bats .github/tests/lint-json-dup-keys.bats
# Or:  make test-lint-scripts

SCRIPT="$BATS_TEST_DIRNAME/../../scripts/lint-json-dup-keys.py"

setup() {
    DIR="$(mktemp -d)"
}

teardown() {
    rm -rf "$DIR"
}

# write <name> <content>
write() {
    printf '%s\n' "$2" > "$DIR/$1"
}

@test "clean file passes" {
    write ok.json '{"packages": {"a": {"extra-files": [1]}, "b": {"extra-files": [2]}}}'
    run "$SCRIPT" "$DIR/ok.json"
    [ "$status" -eq 0 ]
}

@test "same key in sibling objects is not a duplicate" {
    write ok.json '{"a": {"x": 1}, "b": {"x": 2}}'
    run "$SCRIPT" "$DIR/ok.json"
    [ "$status" -eq 0 ]
}

@test "duplicate key in one object fails and names the key" {
    write dup.json '{"packages": {"sdk/rs": {"release-type": "rust", "extra-files": [1], "extra-files": [2]}}}'
    run "$SCRIPT" "$DIR/dup.json"
    [ "$status" -eq 1 ]
    [[ "$output" == *"duplicate key 'extra-files'"* ]]
    [[ "$output" == *"dup.json"* ]]
}

@test "duplicate at top level fails" {
    write dup.json '{"a": 1, "a": 2}'
    run "$SCRIPT" "$DIR/dup.json"
    [ "$status" -eq 1 ]
}

@test "duplicate inside an array element fails" {
    write dup.json '{"l": [{"k": 1, "k": 1}]}'
    run "$SCRIPT" "$DIR/dup.json"
    [ "$status" -eq 1 ]
}

@test "every file is checked, a later duplicate still fails" {
    write ok.json '{"a": 1}'
    write dup.json '{"a": 1, "a": 1}'
    run "$SCRIPT" "$DIR/ok.json" "$DIR/dup.json"
    [ "$status" -eq 1 ]
}

@test "invalid JSON exits 2" {
    write bad.json '{"a": '
    run "$SCRIPT" "$DIR/bad.json"
    [ "$status" -eq 2 ]
}

@test "missing file exits 2" {
    run "$SCRIPT" "$DIR/none.json"
    [ "$status" -eq 2 ]
}

@test "default files in the repo are clean" {
    run bash -c "cd '$BATS_TEST_DIRNAME/../..' && scripts/lint-json-dup-keys.py"
    [ "$status" -eq 0 ]
}
