// Copyright 2026 Tamás Gulacsi. All rights reserved.
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package soaphlp_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tgulacsi/go/soaphlp"
)

type trackingBody struct {
	io.Reader
	closed atomic.Bool
}

func (b *trackingBody) Close() error {
	b.closed.Store(true)
	return nil
}

func trackedResponse(status int, body string) (*http.Response, *trackingBody) {
	tb := &trackingBody{Reader: strings.NewReader(body)}
	return &http.Response{
		StatusCode: status,
		Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Header:     make(http.Header),
		Body:       tb,
	}, tb
}

func TestCallClosesBodyOnSuccess(t *testing.T) {
	var tb *trackingBody
	cl := soaphlp.NewClient("http://example.invalid", "", doerFunc(func(*http.Request) (*http.Response, error) {
		resp, body := trackedResponse(http.StatusOK, `<Envelope><Body><OK/></Body></Envelope>`)
		tb = body
		return resp, nil
	}))

	if _, err := cl.Call(context.Background(), io.Discard, "m", strings.NewReader("<req/>")); err != nil {
		t.Fatalf("Call: %v", err)
	}
	if tb == nil || !tb.closed.Load() {
		t.Fatal("response body was not closed")
	}
}

func TestCallClosesBodyOnHTTPError(t *testing.T) {
	var tb *trackingBody
	cl := soaphlp.NewClient("http://example.invalid", "", doerFunc(func(*http.Request) (*http.Response, error) {
		resp, body := trackedResponse(http.StatusInternalServerError, "<error/>")
		tb = body
		return resp, nil
	}))

	_, err := cl.Call(context.Background(), io.Discard, "m", strings.NewReader("<req/>"))
	var statusErr *soaphlp.HTTPStatusError
	if !errors.As(err, &statusErr) {
		t.Fatalf("Call error = %v (%T), want *soaphlp.HTTPStatusError", err, err)
	}
	if statusErr.Body != "<error/>" {
		t.Errorf("HTTPStatusError.Body = %q, want %q", statusErr.Body, "<error/>")
	}
	if tb == nil || !tb.closed.Load() {
		t.Fatal("response body was not closed")
	}
}

func TestRoundTripClosesBodyOnFault(t *testing.T) {
	const body = `<Envelope><Body><Fault>` +
		`<faultcode>Server</faultcode><faultstring>boom</faultstring>` +
		`</Fault></Body></Envelope>`
	var tb *trackingBody
	rt := soaphlp.NewTransport(roundTripFunc(func(*http.Request) (*http.Response, error) {
		resp, tracked := trackedResponse(http.StatusOK, body)
		tb = tracked
		return resp, nil
	}))

	_, err := rt.RoundTrip(httptest.NewRequest("POST", "http://example.invalid", nil))
	var fault *soaphlp.Fault
	if !errors.As(err, &fault) {
		t.Fatalf("RoundTrip error = %v (%T), want *soaphlp.Fault", err, err)
	}
	if fault.Reason != "boom" {
		t.Errorf("Fault.Reason = %q, want boom", fault.Reason)
	}
	if tb == nil || !tb.closed.Load() {
		t.Fatal("response body was not closed")
	}
}

func TestRoundTripClosesBodyOnParseError(t *testing.T) {
	var tb *trackingBody
	rt := soaphlp.NewTransport(roundTripFunc(func(*http.Request) (*http.Response, error) {
		resp, tracked := trackedResponse(http.StatusOK, `<a><b></a>`)
		tb = tracked
		return resp, nil
	}))

	if _, err := rt.RoundTrip(httptest.NewRequest("POST", "http://example.invalid", nil)); err == nil {
		t.Fatal("RoundTrip = nil, want a parse error")
	}
	if tb == nil || !tb.closed.Load() {
		t.Fatal("response body was not closed")
	}
}

func TestRoundTripKeepsBodyOpenOnSuccess(t *testing.T) {
	const body = `<Envelope><Body><OK>payload</OK></Body></Envelope>`
	var tb *trackingBody
	rt := soaphlp.NewTransport(roundTripFunc(func(*http.Request) (*http.Response, error) {
		resp, tracked := trackedResponse(http.StatusOK, body)
		tb = tracked
		return resp, nil
	}))

	resp, err := rt.RoundTrip(httptest.NewRequest("POST", "http://example.invalid", nil))
	if err != nil {
		t.Fatalf("RoundTrip: %v", err)
	}
	if tb.closed.Load() {
		t.Fatal("response body was closed before the caller could read it")
	}
	if got := readAll(t, resp.Body); got != body {
		t.Errorf("body = %q, want %q", got, body)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if !tb.closed.Load() {
		t.Fatal("caller's Close did not reach the underlying body")
	}
}

func TestFindBodyWritesNothingToStdout(t *testing.T) {
	const body = `<?xml version="1.0"?><Envelope><Header><H>secret</H></Header><Body><X/></Body></Envelope>`

	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w

	var hdr struct {
		Header string `xml:",innerxml"`
	}
	dec, findErr := soaphlp.FindBody(&hdr, strings.NewReader(body))

	os.Stdout = old
	w.Close()
	out, _ := io.ReadAll(r)
	r.Close()

	if findErr != nil {
		t.Fatalf("FindBody: %v", findErr)
	}
	if dec == nil {
		t.Fatal("FindBody returned a nil decoder")
	}
	if len(out) != 0 {
		t.Fatalf("FindBody wrote %q to stdout, want nothing", out)
	}
}
