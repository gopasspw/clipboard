//go:build !windows && !darwin && !plan9
// +build !windows,!darwin,!plan9

package clipboard

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeFakeExecutable(t *testing.T, dir, name, body string) string {
	t.Helper()

	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o700); err != nil {
		t.Fatalf("failed to write fake %s: %v", name, err)
	}

	return p
}

func TestNewWrapperWaylandWithSensitive(t *testing.T) {
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args.txt")
	dataFile := filepath.Join(dir, "data.bin")

	writeFakeExecutable(t, dir, wlcopy, `#!/bin/sh
if [ "$1" = "--help" ]; then
  printf 'Options:\n\t--sensitive\tHint that the content is sensitive.\n'
  exit 0
fi
printf '%s\n' "$@" > "$TEST_ARGS_FILE"
/bin/cat > "$TEST_DATA_FILE"
`)
	writeFakeExecutable(t, dir, wlpaste, `#!/bin/sh
/bin/cat "$TEST_DATA_FILE"
`)

	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	t.Setenv("PATH", dir)
	t.Setenv("TEST_ARGS_FILE", argsFile)
	t.Setenv("TEST_DATA_FILE", dataFile)

	w := newWrapper()
	if !w.supported {
		t.Fatal("expected Wayland wrapper to be supported")
	}
	if !reflect.DeepEqual(w.copyCmdArgs, []string{wlcopy}) {
		t.Errorf("copyCmdArgs = %v, want %v", w.copyCmdArgs, []string{wlcopy})
	}
	if !reflect.DeepEqual(w.copySecretArgs, []string{wlcopy, "--sensitive"}) {
		t.Errorf("copySecretArgs = %v, want %v", w.copySecretArgs, []string{wlcopy, "--sensitive"})
	}
	if !reflect.DeepEqual(w.pasteCmdArgs, []string{wlpaste, "--no-newline"}) {
		t.Errorf("pasteCmdArgs = %v, want %v", w.pasteCmdArgs, []string{wlpaste, "--no-newline"})
	}

	// Secret write must pass --sensitive (not --type x-kde-passwordManagerHint/secret)
	// and preserve trailing newlines verbatim.
	const wantSecret = "s3cr3t-pass\n"
	if err := w.writeAll(t.Context(), []byte(wantSecret), true); err != nil {
		t.Fatalf("writeAll(secret=true) failed: %v", err)
	}
	gotArgs, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(gotArgs)) != "--sensitive" {
		t.Errorf("wl-copy secret args = %q, want %q", strings.TrimSpace(string(gotArgs)), "--sensitive")
	}
	gotData, err := w.readAll(t.Context())
	if err != nil {
		t.Fatalf("readAll failed: %v", err)
	}
	if string(gotData) != wantSecret {
		t.Errorf("readAll = %q, want %q", string(gotData), wantSecret)
	}

	// Non-secret write must invoke plain wl-copy with no flags.
	const wantPlain = "plain-text"
	if err := w.writeAll(t.Context(), []byte(wantPlain), false); err != nil {
		t.Fatalf("writeAll(secret=false) failed: %v", err)
	}
	gotArgs, err = os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(gotArgs)) != "" {
		t.Errorf("wl-copy non-secret args = %q, want empty", strings.TrimSpace(string(gotArgs)))
	}
	gotData, err = w.readAll(t.Context())
	if err != nil {
		t.Fatalf("readAll failed: %v", err)
	}
	if string(gotData) != wantPlain {
		t.Errorf("readAll = %q, want %q", string(gotData), wantPlain)
	}
}

func TestNewWrapperWaylandWithoutSensitive(t *testing.T) {
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args.txt")
	dataFile := filepath.Join(dir, "data.bin")

	// Legacy wl-copy (< 2.3.0) does not advertise --sensitive in --help.
	writeFakeExecutable(t, dir, wlcopy, `#!/bin/sh
if [ "$1" = "--help" ]; then
  printf 'Options:\n\t-t, --type mime/type\tOverride the inferred MIME type.\n'
  exit 0
fi
printf '%s\n' "$@" > "$TEST_ARGS_FILE"
/bin/cat > "$TEST_DATA_FILE"
`)
	writeFakeExecutable(t, dir, wlpaste, `#!/bin/sh
/bin/cat "$TEST_DATA_FILE"
`)

	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	t.Setenv("PATH", dir)
	t.Setenv("TEST_ARGS_FILE", argsFile)
	t.Setenv("TEST_DATA_FILE", dataFile)

	w := newWrapper()
	if !w.supported {
		t.Fatal("expected Wayland wrapper to be supported")
	}
	if len(w.copySecretArgs) != 0 {
		t.Errorf("copySecretArgs = %v, want empty fallback to standard wl-copy", w.copySecretArgs)
	}

	const wantSecret = "legacy-wl-secret\n"
	if err := w.writeAll(t.Context(), []byte(wantSecret), true); err != nil {
		t.Fatalf("writeAll(secret=true) failed: %v", err)
	}
	gotArgs, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(gotArgs)) != "" {
		t.Errorf("legacy wl-copy secret args = %q, want empty (must not override MIME type)", strings.TrimSpace(string(gotArgs)))
	}
	gotData, err := w.readAll(t.Context())
	if err != nil {
		t.Fatalf("readAll failed: %v", err)
	}
	if string(gotData) != wantSecret {
		t.Errorf("readAll = %q, want %q", string(gotData), wantSecret)
	}
}

func TestNewWrapperWaylandHelpErrorFallsBack(t *testing.T) {
	dir := t.TempDir()

	writeFakeExecutable(t, dir, wlcopy, "#!/bin/sh\nexit 1\n")
	writeFakeExecutable(t, dir, wlpaste, "#!/bin/sh\nexit 0\n")

	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	t.Setenv("PATH", dir)

	w := newWrapper()
	if !w.supported {
		t.Fatal("expected Wayland wrapper to be supported")
	}
	if len(w.copySecretArgs) != 0 {
		t.Errorf("copySecretArgs = %v, want empty when --help fails", w.copySecretArgs)
	}
}

func TestNewWrapperX11AndUnsupported(t *testing.T) {
	t.Run("xclip", func(t *testing.T) {
		dir := t.TempDir()
		writeFakeExecutable(t, dir, xclip, "#!/bin/sh\nexit 0\n")
		t.Setenv("WAYLAND_DISPLAY", "")
		t.Setenv("PATH", dir)

		w := newWrapper()
		if !w.supported {
			t.Fatal("expected xclip wrapper to be supported")
		}
		if !reflect.DeepEqual(w.copyCmdArgs, xclipCopyArgs) {
			t.Errorf("copyCmdArgs = %v, want %v", w.copyCmdArgs, xclipCopyArgs)
		}
		if len(w.copySecretArgs) != 0 {
			t.Errorf("copySecretArgs = %v, want empty", w.copySecretArgs)
		}
	})

	t.Run("xsel", func(t *testing.T) {
		dir := t.TempDir()
		writeFakeExecutable(t, dir, xsel, "#!/bin/sh\nexit 0\n")
		t.Setenv("WAYLAND_DISPLAY", "")
		t.Setenv("PATH", dir)

		w := newWrapper()
		if !w.supported {
			t.Fatal("expected xsel wrapper to be supported")
		}
		if !reflect.DeepEqual(w.copyCmdArgs, xselCopyArgs) {
			t.Errorf("copyCmdArgs = %v, want %v", w.copyCmdArgs, xselCopyArgs)
		}
	})

	t.Run("unsupported", func(t *testing.T) {
		dir := t.TempDir()
		t.Setenv("WAYLAND_DISPLAY", "")
		t.Setenv("PATH", dir)

		w := newWrapper()
		if !w.unsupported() {
			t.Fatal("expected wrapper to be unsupported when no clipboard tools exist")
		}
		if err := w.writeAll(t.Context(), []byte("x"), true); err == nil {
			t.Error("expected error from unsupported writeAll")
		}
		if _, err := w.readAll(t.Context()); err == nil {
			t.Error("expected error from unsupported readAll")
		}
	})
}
