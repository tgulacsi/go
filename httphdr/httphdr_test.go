//  Copyright 2017, 2026 Tamás Gulácsi
//
// SPDX-License-Identifier: AGPL-3.0

package httphdr

import (
	"testing"
	"time"
)

func TestAccept(t *testing.T) {
	a := Accept([]string{"application/pdf", "application/zip", "{*/pdf"})
	for k, want := range map[string]int{
		"application/pdf": 0,
		"application/zip": 1,
	} {
		t.Log(k+":", parseMediaRanges(k))
		if got := a.Match(k); got != want {
			t.Errorf("%q got %d, wanted %d.", k, got, want)
		}
	}
}

func TestContentDisposition(t *testing.T) {
	tests := []struct {
		name     string
		dispType string
		filename string
		want     string
	}{
		{
			name:     "ascii",
			dispType: "attachment",
			filename: "file.txt",
			want:     `attachment; filename="file.txt"`,
		},
		{
			name:     "space",
			dispType: "inline",
			filename: "a b.txt",
			want:     `inline; filename="a b.txt"`,
		},
		{
			name:     "quote",
			dispType: "attachment",
			filename: `a"b.txt`,
			want:     `attachment; filename="a\"b.txt"`,
		},
		{
			name:     "backslash",
			dispType: "attachment",
			filename: `a\b.txt`,
			want:     `attachment; filename="a\\b.txt"`,
		},
		{
			name:     "latin1-and-hungarian",
			dispType: "attachment",
			filename: "árvíztűrő.txt",
			want:     `attachment; filename="_rv_zt_r_.txt"; filename*=UTF-8''%C3%A1rv%C3%ADzt%C5%B1r%C5%91.txt`,
		},
		{
			name:     "emoji",
			dispType: "attachment",
			filename: "😀.txt",
			want:     `attachment; filename="_.txt"; filename*=UTF-8''%F0%9F%98%80.txt`,
		},
		{
			name:     "attr-chars-and-space",
			dispType: "attachment",
			filename: "é a!b.txt",
			want:     `attachment; filename="_ a!b.txt"; filename*=UTF-8''%C3%A9%20a!b.txt`,
		},
		{
			name:     "newline",
			dispType: "attachment",
			filename: "a\nb",
			want:     `attachment; filename="a_b"; filename*=UTF-8''a%0Ab`,
		},
		{
			name:     "disp-type-control",
			dispType: "att\nachment",
			filename: "x.txt",
			want:     `att_achment; filename="x.txt"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ContentDisposition(tt.dispType, tt.filename); got != tt.want {
				t.Errorf("ContentDisposition(%q, %q) = %q, want %q", tt.dispType, tt.filename, got, tt.want)
			}
		})
	}
}

func TestParseRetryAfter(t *testing.T) {
	dt := time.Date(1994, time.November, 6, 8, 49, 37, 0, time.UTC)
	abs := func(d time.Duration) time.Duration { return max(d, -d) }
	for in, want := range map[string]time.Time{
		"":                               time.Time{},
		"120":                            time.Now().Add(2 * time.Minute),
		"Sun, 06 Nov 1994 08:49:37 GMT":  dt, // IMF-fixdate
		"Sunday, 06-Nov-94 08:49:37 GMT": dt, // obsolete RFC 850 format
		"Sun Nov  6 08:49:37 1994":       dt, // ANSI C's asctime() format
	} {
		if got := ParseRetryAfter(in); !got.Equal(want) && abs(got.Sub(want)) >= time.Second {
			t.Errorf("%s: got %s, wanted %s.", in, got, want)
		}
	}
}
