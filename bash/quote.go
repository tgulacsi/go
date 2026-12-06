// Copyright 2026 Tamás Gulácsi. All rights reserved.
//
// SPDX-License-Identifier: AGPL-3.0

// Package bash provides helpers for quoting and unquoting shell words.
package bash

import (
	"bufio"
	"io"
	"strings"
)

// Unquote interprets a bash-quoted string, removing one level of quoting and
// backslash escapes. Single-quoted, double-quoted and bare parts may be
// concatenated in one word (e.g. abc'12'3). It does not expand parameters,
// command substitutions or globs; escaped forms are returned literally.
func Unquote(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		switch s[i] {
		case '\'':
			j := strings.IndexByte(s[i+1:], '\'')
			if j < 0 {
				b.WriteByte(s[i])
				i++
				continue
			}
			b.WriteString(s[i+1 : i+1+j])
			i += j + 2
		case '"':
			i++
			for i < len(s) && s[i] != '"' {
				if s[i] == '\\' && i+1 < len(s) {
					switch s[i+1] {
					case '\\', '"', '$', '`':
						i++
						b.WriteByte(s[i])
						i++
						continue
					case '\n':
						i += 2
						continue
					}
				}
				b.WriteByte(s[i])
				i++
			}
			if i < len(s) {
				i++ // closing quote
			}
		case '\\':
			if i+1 < len(s) {
				i++
				b.WriteByte(s[i])
			} else {
				b.WriteByte('\\')
			}
			i++
		default:
			b.WriteByte(s[i])
			i++
		}
	}
	return b.String()
}

// Quote returns s quoted for safe use as a single bash word.
func Quote(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	_ = QuoteWrite(&b, s)
	return b.String()
}

// QuoteWrite writes the words to w, separated by spaces, each quoted for safe
// use as a bash word.
func QuoteWrite(w io.Writer, ss ...string) error {
	var n int
	for _, s := range ss {
		n += len(s) + 3
	}
	bw := bufio.NewWriterSize(w, n)
	for i, s := range ss {
		if i != 0 {
			if err := bw.WriteByte(' '); err != nil {
				return err
			}
		}
		if err := quoteWriteOne(bw, s); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// QuotePrint returns the words quoted and separated by spaces.
func QuotePrint(ss []string) string {
	var b strings.Builder
	_ = QuoteWrite(&b, ss...)
	return b.String()
}

func quoteWriteOne(bw *bufio.Writer, s string) error {
	if s != "" && isSafeWord(s) {
		_, err := bw.WriteString(s)
		return err
	}
	if err := bw.WriteByte('\''); err != nil {
		return err
	}
	for i := 0; i < len(s); i++ {
		if s[i] == '\'' {
			if _, err := bw.WriteString(`'\''`); err != nil {
				return err
			}
			continue
		}
		if err := bw.WriteByte(s[i]); err != nil {
			return err
		}
	}
	return bw.WriteByte('\'')
}

// isSafeWord reports whether s contains only characters that are literal in
// bash when unquoted. It deliberately excludes ~ (tilde expansion) and
// ! (history expansion).
func isSafeWord(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
			strings.IndexByte("@%+=:,./_-", c) >= 0 {
			continue
		}
		return false
	}
	return true
}
