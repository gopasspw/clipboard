// Copyright 2013 @atotto. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build darwin
// +build darwin

package clipboard

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestCopyViaOsascriptNoShellAndBase64 verifies that copyViaOsascript decodes
// the base64 payload natively in AppleScriptObjC without invoking "do shell
// script" or /bin/sh, never passes the secret in argv, and preserves trailing
// newlines verbatim.
func TestCopyViaOsascriptNoShellAndBase64(t *testing.T) {
	dir := t.TempDir()
	scriptFile := filepath.Join(dir, "captured.applescript")
	argsFile := filepath.Join(dir, "captured.args")
	stub := filepath.Join(dir, "osascript")
	stubBody := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$CLIPBOARD_TEST_ARGS\"\n/bin/cat > \"$CLIPBOARD_TEST_SCRIPT\"\nprintf 'true\\n'\n"
	if err := os.WriteFile(stub, []byte(stubBody), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLIPBOARD_TEST_SCRIPT", scriptFile)
	t.Setenv("CLIPBOARD_TEST_ARGS", argsFile)

	orig := osascriptPath
	osascriptPath = stub
	t.Cleanup(func() { osascriptPath = orig })

	b64Pattern := regexp.MustCompile(`(?m)^set rawData to current application's NSData's alloc\(\)'s initWithBase64EncodedString:"([A-Za-z0-9+/=]*)" options:0$`)

	cases := []string{
		"s3cr3t-pass",
		"trailing-newline\n",
		"multi\nline\n\n",
		"trailing-crlf\r\n",
		`p@$$w0rd "quoted" & <tags>`,
		"日本語 éèê 💩☃",
		"",
	}

	for _, want := range cases {
		if err := copyViaOsascript(t.Context(), want); err != nil {
			t.Fatalf("copyViaOsascript(%q) returned error: %v", want, err)
		}

		argsBytes, err := os.ReadFile(argsFile)
		if err != nil {
			t.Fatal(err)
		}
		if gotArgs := strings.TrimSpace(string(argsBytes)); gotArgs != "-" {
			t.Errorf("osascript argv = %q, want %q", gotArgs, "-")
		}

		scriptBytes, err := os.ReadFile(scriptFile)
		if err != nil {
			t.Fatal(err)
		}
		script := string(scriptBytes)

		for _, forbidden := range []string{"do shell script", "/bin/sh", "base64 -D", "use scripting additions"} {
			if strings.Contains(script, forbidden) {
				t.Errorf("generated AppleScript must not contain %q:\n%s", forbidden, script)
			}
		}

		for _, required := range []string{
			`use framework "Foundation"`,
			`use framework "AppKit"`,
			`if rawData is missing value then error`,
			`set pw to current application's NSString's alloc()'s initWithData:rawData encoding:(current application's NSUTF8StringEncoding)`,
			`if pw is missing value then error`,
			`pb's clearContents()`,
			`pb's setString:"" forType:"org.nspasteboard.ConcealedType"`,
			`pb's setString:pw forType:type`,
		} {
			if !strings.Contains(script, required) {
				t.Errorf("generated AppleScript missing %q:\n%s", required, script)
			}
		}

		match := b64Pattern.FindStringSubmatch(script)
		if len(match) != 2 {
			t.Fatalf("NSData base64 decoder line not found in generated AppleScript:\n%s", script)
		}
		got, err := base64.StdEncoding.DecodeString(match[1])
		if err != nil {
			t.Fatalf("invalid base64 in generated AppleScript: %v", err)
		}
		if string(got) != want {
			t.Errorf("decoded password = %q, want %q", string(got), want)
		}
	}
}

// TestCopyViaOsascriptSuccess verifies that copyViaOsascript writes the
// expected value to the system clipboard and returns no error.
func TestCopyViaOsascriptSuccess(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping osascript integration test in short mode")
	}

	ctx := t.Context()
	const want = "s3cr3t-pass"

	if err := copyViaOsascript(ctx, want); err != nil {
		t.Fatalf("copyViaOsascript returned error: %v", err)
	}

	got, err := readAll(ctx)
	if err != nil {
		t.Fatalf("readAll failed: %v", err)
	}
	if string(got) != want {
		t.Errorf("clipboard = %q, want %q", got, want)
	}
}

// TestCopyViaOsascriptSpecialChars verifies that passwords containing
// characters that are special in AppleScript string literals (quotes,
// ampersands, angle brackets) survive the base64 round-trip correctly.
func TestCopyViaOsascriptSpecialChars(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping osascript integration test in short mode")
	}

	ctx := t.Context()
	const want = `p@$$w0rd "quoted" & <tags>`

	if err := copyViaOsascript(ctx, want); err != nil {
		t.Fatalf("copyViaOsascript returned error: %v", err)
	}

	got, err := readAll(ctx)
	if err != nil {
		t.Fatalf("readAll failed: %v", err)
	}
	if string(got) != want {
		t.Errorf("clipboard = %q, want %q", got, want)
	}
}

// TestCopyViaOsascriptTrailingNewline verifies that passwords with trailing
// newlines survive the AppleScriptObjC round-trip without newline stripping.
func TestCopyViaOsascriptTrailingNewline(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping osascript integration test in short mode")
	}

	ctx := t.Context()
	for _, want := range []string{"s3cr3t-pass\n", "line1\nline2\n\n", "trailing-crlf\r\n"} {
		if err := copyViaOsascript(ctx, want); err != nil {
			t.Fatalf("copyViaOsascript(%q) returned error: %v", want, err)
		}

		got, err := readAll(ctx)
		if err != nil {
			t.Fatalf("readAll failed: %v", err)
		}
		if string(got) != want {
			t.Errorf("clipboard = %q, want %q", string(got), want)
		}
	}
}

// TestWriteAllSecretFallback verifies that when osascript is unavailable,
// writeAll quietly falls back to pbcopy and still places the text on the
// clipboard without returning an error.
func TestWriteAllSecretFallback(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping osascript integration test in short mode")
	}

	// Point osascriptPath at a nonexistent binary so that copyViaOsascript
	// always fails and the pbcopy fallback path inside writeAll is exercised.
	orig := osascriptPath
	osascriptPath = "/nonexistent-osascript-binary"
	t.Cleanup(func() { osascriptPath = orig })

	ctx := t.Context()
	const want = "fallback-test-pass"

	if err := writeAll(ctx, []byte(want), true); err != nil {
		t.Fatalf("writeAll (secret, fallback) returned error: %v", err)
	}

	got, err := readAll(ctx)
	if err != nil {
		t.Fatalf("readAll failed: %v", err)
	}
	if string(got) != want {
		t.Errorf("clipboard = %q, want %q", got, want)
	}
}
