//  Copyright 2017, 2026 Tamás Gulácsi
//
// SPDX-License-Identifier: AGPL-3.0

// Package httphdr provides some support for HTTP headers.
package httphdr

import (
	"bytes"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var bPool = sync.Pool{New: func() any { return bytes.NewBuffer(make([]byte, 0, 128)) }}

// ContentDisposition returns a formatted http://tools.ietf.org/html/rfc6266 header.
//
// Non-ASCII filenames are sent both as a sanitized ASCII fallback in filename=
// and as a UTF-8 percent-encoded filename*= value, as required by RFC 6266.
// Control characters (including CR and LF) are replaced in the fallback and
// percent-encoded in filename*, so the result is always a single header line.
func ContentDisposition(dispType string, filename string) string {
	b := bPool.Get().(*bytes.Buffer)
	defer func() {
		b.Reset()
		bPool.Put(b)
	}()
	for _, r := range dispType {
		if r < 0x20 || r == 0x7f {
			b.WriteByte('_')
		} else {
			b.WriteRune(r)
		}
	}

	b.WriteString(`; filename="`)
	ascii := true
	for _, r := range filename {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r >= 0x20 && r < 0x7f:
			b.WriteRune(r)
		default:
			b.WriteByte('_')
			ascii = false
		}
	}
	b.WriteByte('"')
	if ascii {
		return b.String()
	}

	b.WriteString(`; filename*=UTF-8''`)
	for i := 0; i < len(filename); i++ {
		if c := filename[i]; isAttrChar(c) {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(b, "%%%02X", c)
		}
	}
	return b.String()
}

// isAttrChar reports whether c is an RFC 5987 attr-char.
func isAttrChar(c byte) bool {
	switch {
	case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9':
		return true
	}
	switch c {
	case '!', '#', '$', '&', '+', '-', '.', '^', '_', '`', '|', '~':
		return true
	}
	return false
}

type Accept []string

// Match the given Accept header, returning the matching index.
//
// Parts of the code is copied from github.com/jchannon/negotiator.
func (A Accept) Match(accept string) int {
	if len(A) == 0 {
		return -1
	}
	if accept == "" {
		return 0
	}

	for _, mr := range parseMediaRanges(accept) {
		if len(mr.Value) == 0 {
			continue
		}

		if strings.EqualFold(mr.Value, "*/*") {
			return 0
		}

		for i, s := range A {
			if doesMatch(s, mr.Value) {
				return i
			}
		}
	}
	return -1
}

func split(x string) (a, b string) {
	a, b = x, "*"
	if i := strings.IndexByte(x, '/'); i >= 0 {
		a, b = x[:i], x[i+1:]
	}
	if a == "" {
		a = "*"
	}
	if b == "" {
		b = "*"
	}
	return a, b
}

func doesMatch(needle, candidate string) bool {
	nA, nB := split(needle)
	cA, cB := split(candidate)
	return (strings.EqualFold(cA, "*") || strings.EqualFold(nA, "*") || strings.EqualFold(cA, nA)) &&
		(strings.EqualFold(cB, "*") || strings.EqualFold(nB, "*") || strings.EqualFold(cB, nB))
}

const (
	// parameteredMediaRangeWeight is the default weight of a media range with an
	// accept-param
	parameteredMediaRangeWeight float64 = 1.0 //e.g text/html;level=1
	// typeSubtypeMediaRangeWeight is the default weight of a media range with
	// type and subtype defined
	typeSubtypeMediaRangeWeight float64 = 0.9 //e.g text/html
	// typeStarMediaRangeWeight is the default weight of a media range with a type
	// defined but * for subtype
	typeStarMediaRangeWeight float64 = 0.8 //e.g text/*
	// starStarMediaRangeWeight is the default weight of a media range with any
	// type or any subtype defined
	starStarMediaRangeWeight float64 = 0.7 //e.g */*
)

// MediaRanges returns prioritized media ranges
func parseMediaRanges(accept string) []weightedValue {
	mrs := strings.Split(accept, ",")
	retVals := make([]weightedValue, 0, len(mrs))

	for _, mr := range mrs {
		mrAndAcceptParam := strings.Split(mr, ";")
		//if no accept-param
		if len(mrAndAcceptParam) == 1 {
			retVals = append(retVals, handleMediaRangeNoAcceptParams(mrAndAcceptParam[0]))
			continue
		}

		retVals = append(retVals, handleMediaRangeWithAcceptParams(mrAndAcceptParam[0], mrAndAcceptParam[1:]))
	}

	//If no Accept header field is present, then it is assumed that the client
	//accepts all media types. If an Accept header field is present, and if the
	//server cannot send a response which is acceptable according to the combined
	//Accept field value, then the server SHOULD send a 406 (not acceptable)
	//response.
	sort.Sort(byWeight(retVals))

	return retVals
}

func handleMediaRangeWithAcceptParams(mediaRange string, acceptParams []string) weightedValue {
	wv := new(weightedValue)
	wv.Value = strings.TrimSpace(mediaRange)
	wv.Weight = parameteredMediaRangeWeight

	for index := range acceptParams {
		ap := strings.ToLower(acceptParams[index])
		if isQualityAcceptParam(ap) {
			wv.Weight = parseQuality(ap)
		} else {
			wv.Value = strings.Join([]string{wv.Value, acceptParams[index]}, ";")
		}
	}
	return *wv
}

func isQualityAcceptParam(acceptParam string) bool {
	return strings.Contains(acceptParam, "q=")
}

func parseQuality(acceptParam string) float64 {
	weight, err := strconv.ParseFloat(strings.SplitAfter(acceptParam, "q=")[1], 64)
	if err != nil {
		weight = 1.0
	}
	return weight
}

func handleMediaRangeNoAcceptParams(mediaRange string) weightedValue {
	wv := new(weightedValue)
	wv.Value = strings.TrimSpace(mediaRange)
	wv.Weight = 0.0

	typeSubtype := strings.Split(wv.Value, "/")
	if len(typeSubtype) == 2 {
		switch {
		//a type of * with a non-star subtype is invalid, so if the type is
		//star the assume that the subtype is too
		case typeSubtype[0] == "*": //&& typeSubtype[1] == "*":
			wv.Weight = starStarMediaRangeWeight
		case typeSubtype[1] == "*":
			wv.Weight = typeStarMediaRangeWeight
		case typeSubtype[1] != "*":
			wv.Weight = typeSubtypeMediaRangeWeight
		}
	} //else invalid media range the weight remains 0.0

	return *wv
}

// weightedValue is a value and associate weight between 0.0 and 1.0
type weightedValue struct {
	Value  string
	Weight float64
}

// ByWeight implements sort.Interface for []WeightedValue based
// on the Weight field. The data will be returned sorted decending
type byWeight []weightedValue

func (a byWeight) Len() int           { return len(a) }
func (a byWeight) Swap(i, j int)      { a[i], a[j] = a[j], a[i] }
func (a byWeight) Less(i, j int) bool { return a[i].Weight > a[j].Weight }

// RedactPassw replaces the password part in URL string with ***.
func RedactPassw(s string) string {
	// http://user:passw@host:port/...
	if i := strings.IndexByte(s, '@'); i >= 0 {
		if j := strings.LastIndexByte(s[:i], ':'); j >= 0 {
			return s[:j+1] + strings.Repeat("*", i-j) + s[i:]
		}
	}
	return s
}

// ParseRetryAfter parses Retry-After header according to RFC9110
//
// https://www.rfc-editor.org/rfc/rfc9110.html#name-retry-after
func ParseRetryAfter(s string) time.Time {
	s = strings.TrimSpace(s)
	if i, err := strconv.ParseInt(s, 10, 32); err == nil {
		return time.Now().Add(time.Duration(i) * time.Second)
	}
	t, _ := http.ParseTime(s)
	return t
}
