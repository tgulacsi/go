// Copyright 2026 Tamás Gulácsi. All rights reserved.
//
// SPDX-License-Identifier: AGPL-3.0

package main

import (
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"slices"
	"testing"

	"github.com/tgulacsi/go/mevv"
)

func TestRewrite(t *testing.T) {
	const rawURL = "http://proxy.example/?address=Budapest&lng=19.0&contr_id=KSZ-1" +
		"&needThunders=1&needWinds=1&from_date=2026-12-01&to_date=2026-12-05"
	req := httptest.NewRequest("GET", rawURL, nil)
	pr := &httputil.ProxyRequest{In: req, Out: req.Clone(req.Context())}

	rewrite(mevv.V2.URL())(pr)

	wantURL, err := url.Parse(mevv.V2.URL())
	if err != nil {
		t.Fatal(err)
	}
	u := pr.Out.URL
	if u.Scheme != wantURL.Scheme || u.Host != wantURL.Host || u.Path != wantURL.Path {
		t.Errorf("URL = %s, want scheme/host/path of %s", u, wantURL)
	}

	q := u.Query()
	for k, want := range map[string]string{
		"address":     "Budapest",
		"language":    "hu_HU",
		"lon":         "19.0",
		"referenceNo": "KSZ-1",
		"date":        "2026-12-03",
		"interval":    "5",
	} {
		if got := q.Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}

	ops := slices.Sorted(slices.Values(q["operation"]))
	for _, want := range []string{"QUERY_LIGHTNING", "QUERY_WIND"} {
		if !slices.Contains(ops, want) {
			t.Errorf("operation = %v, want it to contain %s", ops, want)
		}
	}
}
