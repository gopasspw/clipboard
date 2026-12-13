// Copyright 2013 @atotto. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package clipboard_test

import (
	"testing"

	. "github.com/gopasspw/clipboard"
)

func TestCopyAndPaste(t *testing.T) {
	expected := "日本語"

	err := WriteAllString(t.Context(), expected)
	if err != nil {
		t.Fatal(err)
	}

	actual, err := ReadAllString(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if actual != expected {
		t.Errorf("want %s, got %s", expected, actual)
	}
}

func TestMultiCopyAndPaste(t *testing.T) {
	expected1 := "French: éèêëàùœç"
	expected2 := "Weird UTF-8: 💩☃"

	err := WriteAllString(t.Context(), expected1)
	if err != nil {
		t.Fatal(err)
	}

	actual1, err := ReadAllString(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if actual1 != expected1 {
		t.Errorf("want %s, got %s", expected1, actual1)
	}

	err = WriteAllString(t.Context(), expected2)
	if err != nil {
		t.Fatal(err)
	}

	actual2, err := ReadAllString(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if actual2 != expected2 {
		t.Errorf("want %s, got %s", expected2, actual2)
	}
}

func TestWritePassword(t *testing.T) {
	for _, expected := range []string{"s3cr3t-pass", "s3cr3t-with-newline\n", "日本語 💩\n"} {
		if err := WritePassword(t.Context(), []byte(expected)); err != nil {
			t.Fatalf("WritePassword(%q) failed: %v", expected, err)
		}

		actual, err := ReadAll(t.Context())
		if err != nil {
			t.Fatalf("ReadAll failed: %v", err)
		}

		if string(actual) != expected {
			t.Errorf("want %q, got %q", expected, string(actual))
		}
	}
}

func BenchmarkReadAll(b *testing.B) {
	for b.Loop() {
		ReadAll(b.Context()) //nolint:errcheck
	}
}

func BenchmarkWriteAll(b *testing.B) {
	text := "いろはにほへと"
	for b.Loop() {
		WriteAllString(b.Context(), text) //nolint:errcheck
	}
}
