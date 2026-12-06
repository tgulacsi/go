// Copyright 2026 Tamás Gulácsi. All rights reserved.
//
// SPDX-License-Identifier: AGPL-3.0

package bash_test

import (
	"strings"
	"testing"

	"github.com/tgulacsi/go/bash"
)

func TestQuote(t *testing.T) {
	tests := []struct{ in, want string }{
		{"", "''"},
		{"a", "a"},
		{"a b", "'a b'"},
		{"a;b", "'a;b'"},
		{"a|b", "'a|b'"},
		{"a&b", "'a&b'"},
		{"a>b", "'a>b'"},
		{"a<b", "'a<b'"},
		{"a*b", "'a*b'"},
		{"a?b", "'a?b'"},
		{"a[b]", "'a[b]'"},
		{"a#b", "'a#b'"},
		{"a\nb", "'a\nb'"},
		{"~root", "'~root'"},
		{"!x", "'!x'"},
		{`a'b`, `'a'\''b'`},
		{`'c'`, `''\''c'\'''`},
		{`a"b`, `'a"b'`},
		{`a$b`, `'a$b'`},
		{"a`b", "'a`b'"},
		{`a\b`, `'a\b'`},
		{"a\tb", "'a\tb'"},
	}
	for _, tt := range tests {
		if got := bash.Quote(tt.in); got != tt.want {
			t.Errorf("Quote(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestQuoteWrite(t *testing.T) {
	var buf strings.Builder
	if err := bash.QuoteWrite(&buf, "a", "a b", "'c'", ""); err != nil {
		t.Fatalf("QuoteWrite: %v", err)
	}
	want := `a 'a b' ''\''c'\''' ''`
	if got := buf.String(); got != want {
		t.Errorf("QuoteWrite = %q, want %q", got, want)
	}

	if got, want := bash.QuotePrint([]string{"a", "a b"}), `a 'a b'`; got != want {
		t.Errorf("QuotePrint = %q, want %q", got, want)
	}
}

func TestQuoteUnquoteRoundTrip(t *testing.T) {
	for _, in := range []string{
		"", "a", "a b", "a\tb", "a\nb", "a;b", "a|b", "a&b", "a>b", "a<b",
		"a*b", "a?b", "a[b]", "a#b", "~root", "!x", "'", `"`, `a'b`, `a"b`,
		`a$b`, "a`b", `a\b`, "a'b'c", `'"'"`,
	} {
		if got := bash.Unquote(bash.Quote(in)); got != in {
			t.Errorf("Unquote(Quote(%q)) = %q", in, got)
		}
	}
}

func TestUnquote(t *testing.T) {
	for in, out := range map[string]string{
		"a":              "a",
		"a b":            "a b",
		"'c'":            "c",
		`"a"`:            `a`,
		`"a b \" c"`:     "a b \" c",
		`abc'123'`:       "abc123",
		`"abc'123"`:      "abc'123",
		`"abc\$HOME"`:    `abc$HOME`,
		`abc'12'3'45'`:   "abc12345",
		`"abc'12'3'45'"`: `abc'12'3'45'`,
	} {
		if got, want := bash.Unquote(in), out; got != want {
			t.Errorf("unquote %q: got %q, wanted %q", in, got, want)
		}
	}
}
