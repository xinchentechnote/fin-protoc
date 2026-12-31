#!/usr/bin/env bash
# Cross-language verification of fin-protoc generated code.
#
# Generates code in all eight target languages from the full-grammar fixture
# (internal/parser/testdata/grammar_full.dsl), then compiles it against the
# matching fin-proto-* runtime and runs the generated round-trip tests.
#
# Each language is verified when its toolchain is available and skipped with
# a notice otherwise, so the script is usable on developer machines; CI
# installs every toolchain and therefore enforces all languages. The Zig and
# C checks additionally need their runtime repositories: they are cloned like
# the other runtimes, or taken from $FIN_PROTO_ZIG_RUNTIME /
# $FIN_PROTO_C_RUNTIME (local checkouts) when set. STRICT=1 also fails
# if either runtime is missing.
#
# Usage: scripts/verify_codegen.sh [path-to-fin-protoc-binary]
set -uo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BIN="${1:-$ROOT/bin/fin-protoc}"
DSL="$ROOT/internal/parser/testdata/grammar_full.dsl"
RUNTIME_DIR="${FIN_RUNTIME_DIR:-$ROOT/.verify-runtime}"
RUNTIME_BASE="https://github.com/xinchentechnote"
# STRICT=1 (set by CI) turns SKIP into failure so a missing toolchain or a
# failed runtime clone can never silently green the pipeline.
STRICT="${STRICT:-0}"

FAILED=0
declare -a RESULTS

summary_file="${GITHUB_STEP_SUMMARY:-}"

note() { printf '%s\n' "$*"; }
ok() { RESULTS+=("PASS  $1"); printf '[PASS] %s\n' "$1"; }
fail() { RESULTS+=("FAIL  $1"); printf '[FAIL] %s\n' "$1"; FAILED=$((FAILED + 1)); }
skip() {
	RESULTS+=("SKIP  $1"); printf '[SKIP] %s\n' "$1"
	if [ "$STRICT" = 1 ]; then FAILED=$((FAILED + 1)); fi
}

ensure_runtime() {
	local repo="$1"
	local dest="$RUNTIME_DIR/$repo"
	# A local checkout may be a source archive without Git metadata.
	[ -d "$dest" ] && return 0
	mkdir -p "$RUNTIME_DIR"
	# submodules may point at SSH URLs a CI runner cannot reach; retry
	# without them before giving up
	if ! git clone -q --depth 1 --recurse-submodules --shallow-submodules \
		"$RUNTIME_BASE/$repo.git" "$dest" 2>"$WORK/clone-$repo.log"; then
		rm -rf "$dest"
		if ! git clone -q --depth 1 "$RUNTIME_BASE/$repo.git" "$dest" \
			2>>"$WORK/clone-$repo.log"; then
			note "clone $repo failed:" && tail -3 "$WORK/clone-$repo.log"
			return 1
		fi
	fi
}

WORK="$(mktemp -d)" || exit 1
trap 'rm -rf "$WORK"' EXIT

if [ ! -x "$BIN" ]; then
	fail "fin-protoc binary not found at $BIN (run make main-build first)"
	print_summary() { :; }
	exit 1
fi

note "== generating all targets from $DSL =="
"$BIN" compile -f "$DSL" \
	-g "$WORK/go" -r "$WORK/rust/src" -j "$WORK/java" \
	-p "$WORK/python" -c "$WORK/cpp" -l "$WORK/lua" -z "$WORK/zigpkg/src/grammar" -C "$WORK/c" || {
	fail "code generation"
	exit 1
}

# Exercise same-named nested matches, forward references and an object list.
"$BIN" compile -f "$ROOT/internal/parser/testdata/nested_match.dsl" \
	-g "$WORK/gomod/nested" -r "$WORK/nested-rs/src" -j "$WORK/java" \
	-p "$WORK/python" -c "$WORK/cpp" -l "$WORK/lua" -z "$WORK/zigpkg/src/nested" -C "$WORK/nested-c" || {
	fail "nested match fixture generation"
	exit 1
}
cp "$ROOT/internal/parser/testdata/nested_match_test.go" "$WORK/gomod/nested/" || exit 1

# A round trip can hide a shared encoder/decoder error. Check field-local
# metadata padding against the same 12 wire bytes in Go and C.
PADDING="$ROOT/internal/parser/testdata/padding"
"$BIN" compile -f "$PADDING/padding.dsl" -g "$WORK/gomod/padding" -C "$WORK/padding" || {
	fail "padding fixture generation"
	exit 1
}
cp "$PADDING/golden_test.go" "$WORK/gomod/padding/" || exit 1

# Check little-endian length backfill across a char discriminator and a
# variable-size match body. The leading zero in 010 must never imply octal.
ENVELOPE="$ROOT/internal/parser/testdata/envelope"
"$BIN" compile -f "$ENVELOPE/envelope.dsl" \
	-g "$WORK/gomod/envelope" -r "$WORK/envelope-rs/src" -C "$WORK/envelope-c" \
	-c "$WORK/cpp" -j "$WORK/java" -p "$WORK/python" -l "$WORK/lua" -z "$WORK/zigpkg/src/envelope" || {
	fail "envelope fixture generation"
	exit 1
}
# The list's own count is part of the measured payload. Both the count
# and each element must use little-endian order.
"$BIN" compile -f "$ENVELOPE/list_block.dsl" \
	-g "$WORK/gomod/envelope" -j "$WORK/java" -p "$WORK/python" -l "$WORK/lua" || {
	fail "list length fixture generation"
	exit 1
}
cp "$ENVELOPE/golden_test.go" "$WORK/gomod/envelope/" || exit 1
cp "$ENVELOPE/ListWireTest.java" "$WORK/java/test/java/com/test/envelope/" || exit 1
cp "$ENVELOPE/list_wire_test.py" "$WORK/python/" || exit 1

# --- Go: build + vet + run generated round-trip tests -----------------------
if command -v go >/dev/null 2>&1; then
	if ensure_runtime fin-proto-go; then
		mkdir -p "$WORK/gomod"
		cp "$WORK/go/"*.go "$WORK/gomod/"
		cat > "$WORK/gomod/go.mod" <<EOF
module fin-protoc-codegen-verify

go 1.24

require (
	github.com/stretchr/testify v1.11.1
	github.com/xinchentechnote/fin-proto-go v0.0.0-00010101000000-000000000000
)

replace github.com/xinchentechnote/fin-proto-go => "$RUNTIME_DIR/fin-proto-go"
EOF
		if (cd "$WORK/gomod" \
			&& { go mod tidy || { sleep 2; go mod tidy; } } \
			&& go build ./... && go vet ./... && go test ./...) \
			>"$WORK/go-verify.log" 2>&1; then
			ok "Go: build + vet + generated tests + padding, envelope, nested match and list bytes"
		else
			tail -15 "$WORK/go-verify.log"
			fail "Go: build/vet/test generated code"
		fi
	else
		skip "Go: could not clone fin-proto-go"
	fi
else
	skip "Go: toolchain not found"
fi

# Run in fresh crates so local runtime sources and tests are never replaced.
verify_rust() {
	local runtime="$RUNTIME_DIR/fin-proto-rs"
	local crate
	cp -R "$runtime/binary-codec" "$runtime/binary-codec-macro" "$WORK/" || return 1
	for crate in rust envelope-rs nested-rs; do
		cp "$runtime/sample-binary/Cargo.toml" "$WORK/$crate/" || return 1
		if [ -f "$runtime/Cargo.lock" ]; then
			cp "$runtime/Cargo.lock" "$WORK/$crate/" || return 1
		fi
		if [ "$crate" = envelope-rs ]; then
			mkdir -p "$WORK/$crate/tests" && cp "$ENVELOPE/golden.rs" "$WORK/$crate/tests/" || return 1
		fi
		cargo test -q --manifest-path "$WORK/$crate/Cargo.toml" || return 1
	done
}

if command -v cargo >/dev/null 2>&1; then
	if ensure_runtime fin-proto-rs; then
		if verify_rust >"$WORK/rust-verify.log" 2>&1; then
			ok "Rust: cargo build + generated tests + envelope bytes"
		else
			tail -30 "$WORK/rust-verify.log"
			fail "Rust: cargo build/test generated code"
		fi
	else
		skip "Rust: could not clone fin-proto-rs"
	fi
else
	skip "Rust: toolchain not found"
fi

# --- Java: compile + run generated JUnit tests in fin-proto-java ------------
JAVA_OK=0
if command -v java >/dev/null 2>&1; then
	# the sample-bin module declares a Java 11 toolchain
	if /usr/libexec/java_home -v 11 >/dev/null 2>&1 \
		|| ls /usr/lib/jvm 2>/dev/null | grep -q 11; then
		JAVA_OK=1
	elif [ -n "${JAVA_HOME:-}" ]; then
		JAVA_OK=1 # CI provides a matching JDK; accept the default one
	fi
fi
if [ "$JAVA_OK" = 1 ] && command -v gradle >/dev/null 2>&1; then
	if ensure_runtime fin-proto-java; then
		# Keep the sample module in the runtime checkout intact.
		if (cd "$RUNTIME_DIR/fin-proto-java" \
			&& mkdir -p "$WORK/gradle-project" \
			&& cp -R gradle gradlew *.gradle codec *-bin "$WORK/gradle-project/" \
			&& cd "$WORK/gradle-project" \
			&& rm -rf sample-bin/src \
			&& cp -R "$WORK/java" sample-bin/src \
			&& ./gradlew -q --no-daemon :sample-bin:test) >"$WORK/java-verify.log" 2>&1; then
			ok "Java: gradle build + generated tests + list bytes"
		else
			tail -30 "$WORK/java-verify.log"
			fail "Java: gradle build/test generated code"
		fi
	else
		skip "Java: could not clone fin-proto-java"
	fi
else
	skip "Java: toolchain (JDK 11 + gradle) not found"
fi

# --- C++: compile + run generated gtest suite ------------------------------
CXX="${CXX:-c++}"
CPP_FLAGS=(-std=c++17)
CPP_LIBS=(-lgtest -lgtest_main -lz -pthread)
if [ "$(uname -s)" = Darwin ]; then
	# The runtime includes <endian.h>. The macOS SDK exposes it under machine/.
	mkdir -p "$WORK/compat" || exit 1
	printf '#include <machine/endian.h>\n' > "$WORK/compat/endian.h" || exit 1
	CPP_FLAGS+=("-I$WORK/compat")
	if command -v pkg-config >/dev/null 2>&1 && pkg-config --exists gtest_main; then
		CPP_FLAGS+=("-I$(pkg-config --variable=includedir gtest_main)")
		CPP_LIBS=("-L$(pkg-config --variable=libdir gtest_main)" "${CPP_LIBS[@]}")
	fi
fi
if command -v "$CXX" >/dev/null 2>&1 && \
	printf '#include <gtest/gtest.h>\n#include <endian.h>\n' | \
		"$CXX" "${CPP_FLAGS[@]}" -x c++ - -fsyntax-only >/dev/null 2>&1; then
	if ensure_runtime fin-proto-cpp; then
		if "$CXX" "${CPP_FLAGS[@]}" -I"$WORK/cpp" -I"$RUNTIME_DIR/fin-proto-cpp" -I"$RUNTIME_DIR/fin-proto-cpp/include" \
			"$WORK/cpp/test/"*_test.cpp \
			"${CPP_LIBS[@]}" -o "$WORK/cpp_test" \
			&& "$WORK/cpp_test"; then
			ok "C++: $CXX build + generated gtest suite"
		else
			fail "C++: compile/run generated code"
		fi
	else
		skip "C++: could not clone fin-proto-cpp"
	fi
else
	skip "C++: C++17 compiler, libgtest and endian.h required"
fi

# --- Python: syntax check, then run generated unittest against fin-proto-py -
if command -v python3 >/dev/null 2>&1; then
	if python3 -m py_compile "$WORK/python/"*.py 2>/dev/null; then
		# the fin-proto-py runtime needs numpy; prefer a reusable venv, fall
		# back to a throwaway one, otherwise only the syntax check remains
		PYBIN=""
		if [ -x "$ROOT/.verify-venv/bin/python" ]; then
			PYBIN="$ROOT/.verify-venv/bin/python"
		elif python3 -m venv "$WORK/venv" 2>/dev/null && "$WORK/venv/bin/pip" install -q numpy >/dev/null 2>&1; then
			PYBIN="$WORK/venv/bin/python"
		fi
		if [ -n "$PYBIN" ] && ensure_runtime fin-proto-py; then
			if (cd "$WORK/python" \
				&& PYTHONPATH="$RUNTIME_DIR/fin-proto-py/lib:$WORK/python" \
				"$PYBIN" -m unittest grammar_full_test nested_frame_test envelope_test list_block_test list_wire_test) >"$WORK/python-verify.log" 2>&1; then
				ok "Python: syntax + generated tests + list bytes"
			else
				tail -20 "$WORK/python-verify.log"
				fail "Python: generated unittest failed"
			fi
		else
			skip "Python: unittest run (venv/numpy or fin-proto-py unavailable)"
		fi
	else
		fail "Python: generated code has syntax errors"
	fi
else
	skip "Python: toolchain not found"
fi

# --- Lua: exercise the generated dissectors with a minimal Wireshark API ----
LUA_BIN="$(command -v lua || command -v lua5.4 || command -v lua5.3 || command -v luajit || true)"
LUAC_BIN="$(command -v luac || command -v luac5.4 || command -v luac5.3 || true)"
if [ -n "$LUA_BIN" ]; then
	if "$LUA_BIN" "$ENVELOPE/wire_test.lua" "$WORK/lua"; then
		ok "Lua: syntax + envelope, nested match and list bytes (Wireshark API stubs)"
	else
		fail "Lua: generated dissector verification"
	fi
elif [ -n "$LUAC_BIN" ]; then
	for f in "$WORK/lua/"*.lua; do
		"$LUAC_BIN" -p "$f" || fail "Lua: syntax error in $f"
	done
	skip "Lua: syntax checked only, interpreter unavailable for wire tests"
else
	skip "Lua: interpreter not found"
fi

# --- Zig: scaffold a package around the generated sources and run tests -----
# The generated code imports the `binary_codec` module provided by
# fin-proto-runtime-bin-zig, wired in through a path dependency. Use a local
# checkout via FIN_PROTO_ZIG_RUNTIME, or clone the published repository.
if command -v zig >/dev/null 2>&1; then
	ZIG_RUNTIME="${FIN_PROTO_ZIG_RUNTIME:-}"
	if [ -n "$ZIG_RUNTIME" ] && [ -d "$ZIG_RUNTIME/src" ]; then
		note "using local zig runtime: $ZIG_RUNTIME"
	elif ensure_runtime fin-proto-runtime-bin-zig; then
		ZIG_RUNTIME="$RUNTIME_DIR/fin-proto-runtime-bin-zig"
	else
		ZIG_RUNTIME=""
	fi
	if [ -z "$ZIG_RUNTIME" ]; then
		skip "Zig: missing fin-proto-runtime-bin-zig (set FIN_PROTO_ZIG_RUNTIME for a local checkout)"
	else
		cat > "$WORK/zigpkg/src/root.zig" <<'EOF'
test {
    _ = @import("grammar/root.zig");
    _ = @import("envelope/root.zig");
    _ = @import("nested/root.zig");
}
EOF
		# build.zig.zon path dependencies must be relative; link the runtime in
		ln -sfn "$(cd "$ZIG_RUNTIME" && pwd)" "$WORK/zigpkg/binary_codec"
		cat > "$WORK/zigpkg/build.zig" <<'EOF'
const std = @import("std");

pub fn build(b: *std.Build) void {
    const target = b.standardTargetOptions(.{});
    const optimize = b.standardOptimizeOption(.{});
    const codec_dep = b.dependency("binary_codec", .{ .target = target, .optimize = optimize });
    const codec_mod = codec_dep.module("binary_codec");
    const mod = b.addModule("fin_protoc_codegen_verify", .{
        .root_source_file = b.path("src/root.zig"),
        .target = target,
        .optimize = optimize,
    });
    mod.addImport("binary_codec", codec_mod);
    const mod_tests = b.addTest(.{ .root_module = mod });
    const test_step = b.step("test", "Run tests");
    test_step.dependOn(&b.addRunArtifact(mod_tests).step);
}
EOF
		cat > "$WORK/zigpkg/build.zig.zon" <<EOF
.{
    .name = .fin_protoc_codegen_verify,
    .version = "0.0.0",
    .fingerprint = 0x199b6ee547ac9ae3, // derived from the package name
    .minimum_zig_version = "0.17.0",
    .dependencies = .{
        .binary_codec = .{ .path = "binary_codec" },
    },
    .paths = .{""},
}
EOF
		if (cd "$WORK/zigpkg" && zig build test >"$WORK/zig-verify.log" 2>&1); then
			ok "Zig: zig build test generated code"
		else
			tail -15 "$WORK/zig-verify.log"
			fail "Zig: zig build test generated code"
		fi
	fi
else
	skip "Zig: toolchain not found"
fi

# --- C: compile generated sources against fin-proto-runtime-bin-c -----------
# The generated tests.c provides main(); one cc invocation builds and the
# binary runs every per-packet round-trip test.
if command -v cc >/dev/null 2>&1; then
	C_RUNTIME="${FIN_PROTO_C_RUNTIME:-}"
	if [ -n "$C_RUNTIME" ] && [ -d "$C_RUNTIME/include" ]; then
		note "using local c runtime: $C_RUNTIME"
	elif ensure_runtime fin-proto-runtime-bin-c; then
		C_RUNTIME="$RUNTIME_DIR/fin-proto-runtime-bin-c"
	else
		C_RUNTIME=""
	fi
	if [ -z "$C_RUNTIME" ]; then
		skip "C: missing fin-proto-runtime-bin-c (set FIN_PROTO_C_RUNTIME for a local checkout)"
	else
		if (cd "$WORK/c" \
			&& cc -std=c11 -Wall -Wextra -O2 -I"$C_RUNTIME/include" -I. \
				*.c "$C_RUNTIME"/src/*.c -o "$WORK/c_test" 2>"$WORK/c-build.log" \
			&& "$WORK/c_test" >"$WORK/c-verify.log" 2>&1 \
			&& cd "$WORK/nested-c" \
			&& cc -std=c11 -Wall -Wextra -O2 -I"$C_RUNTIME/include" -I. \
				*.c "$C_RUNTIME"/src/*.c -o "$WORK/c_nested" 2>>"$WORK/c-build.log" \
			&& "$WORK/c_nested" >>"$WORK/c-verify.log" 2>&1 \
			&& cd "$WORK/padding" \
			&& cc -std=c11 -Wall -Wextra -O2 -I"$C_RUNTIME/include" -I. \
				example.c "$PADDING/golden.c" "$C_RUNTIME"/src/*.c -o "$WORK/c_padding" 2>>"$WORK/c-build.log" \
			&& "$WORK/c_padding" >>"$WORK/c-verify.log" 2>&1 \
			&& cd "$WORK/envelope-c" \
			&& cc -std=c11 -Wall -Wextra -O2 -I"$C_RUNTIME/include" -I. \
				envelope.c trade.c cancel.c "$ENVELOPE/golden.c" "$C_RUNTIME"/src/*.c -o "$WORK/c_envelope" 2>>"$WORK/c-build.log" \
			&& "$WORK/c_envelope" >>"$WORK/c-verify.log" 2>&1); then
			ok "C: cc build + generated tests + padding and envelope bytes"
		else
			tail -15 "$WORK/c-build.log" "$WORK/c-verify.log"
			fail "C: compile/run generated code"
		fi
	fi
else
	skip "C: toolchain not found"
fi

note ""
note "== verification summary =="
for r in "${RESULTS[@]}"; do note "  $r"; done

# publish the summary on the GitHub run page (visible without log access)
if [ -n "$summary_file" ]; then
	{
		echo "### Generated-code verification (grammar, nested matches, padding, envelope)"
		echo ""
		echo "| Result | Check |"
		echo "|--------|-------|"
		for r in "${RESULTS[@]}"; do
			echo "| ${r%% *} | ${r#*  } |"
		done
	} >>"$summary_file"
fi

if [ "$FAILED" -gt 0 ]; then
	note "$FAILED language(s) FAILED"
	exit 1
fi
note "all available toolchains verified"
