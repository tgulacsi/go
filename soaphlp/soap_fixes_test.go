// Copyright 2026 Tamás Gulacsi. All rights reserved.
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package soaphlp_test

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/tgulacsi/go/soaphlp"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

type doerFunc func(*http.Request) (*http.Response, error)

func (f doerFunc) Do(req *http.Request) (*http.Response, error) { return f(req) }

func response(body string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Status:     "200 OK",
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func readAll(t *testing.T, r io.Reader) string {
	t.Helper()
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestParseFaultRestoresBody(t *testing.T) {
	const body = `<?xml version="1.0"?><Envelope><Body><OK>hello</OK></Body></Envelope>`
	resp := response(body)
	if err := soaphlp.ParseFault(resp); err != nil {
		t.Fatalf("ParseFault: %v", err)
	}
	if got := readAll(t, resp.Body); got != body {
		t.Fatalf("body = %q, want %q", got, body)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestParseFaultFindsFault11(t *testing.T) {
	const body = `<?xml version="1.0"?><Envelope><Body><Fault>` +
		`<faultcode>SOAP-ENV:Server</faultcode>` +
		`<faultstring>boom</faultstring>` +
		`<faultactor>me</faultactor>` +
		`<detail>details</detail>` +
		`</Fault></Body></Envelope>`
	resp := response(body)
	err := soaphlp.ParseFault(resp)
	var fault *soaphlp.Fault
	if !errors.As(err, &fault) {
		t.Fatalf("got %v (%T), want *soaphlp.Fault", err, err)
	}
	if fault.Code != "SOAP-ENV:Server" || fault.Reason != "boom" ||
		fault.Actor != "me" || fault.Detail != "details" {
		t.Fatalf("fault = %+v", fault)
	}
	if fault.Response != resp {
		t.Fatal("Fault.Response is not the parsed response")
	}
	if got := readAll(t, resp.Body); got != body {
		t.Fatalf("body = %q, want %q", got, body)
	}
}

// SOAP 1.2 element names must match despite the lower-casing in ParseFault.
func TestParseFaultFindsFault12(t *testing.T) {
	const body = `<Envelope><Body><Fault>` +
		`<Code>Server</Code>` +
		`<Reason>boom</Reason>` +
		`<Role>me</Role>` +
		`<Detail>details</Detail>` +
		`</Fault></Body></Envelope>`
	resp := response(body)
	err := soaphlp.ParseFault(resp)
	var fault *soaphlp.Fault
	if !errors.As(err, &fault) {
		t.Fatalf("got %v (%T), want *soaphlp.Fault", err, err)
	}
	if fault.Code != "Server" || fault.Reason != "boom" ||
		fault.Actor != "me" || fault.Detail != "details" {
		t.Fatalf("fault = %+v", fault)
	}
}

func TestParseFaultSurfacesTokenError(t *testing.T) {
	const body = `<Envelope><Body><Fault></Body>`
	resp := response(body)

	err := soaphlp.ParseFault(resp)
	if err == nil {
		t.Fatal("expected an error for malformed XML")
	}
	var fault *soaphlp.Fault
	if errors.As(err, &fault) {
		t.Fatalf("expected a non-fault error, got %v", err)
	}
	// The body must still be reconstructable after an early decode error.
	if got := readAll(t, resp.Body); got != body {
		t.Fatalf("restored body = %q, want %q", got, body)
	}
}

func TestParseFaultNil(t *testing.T) {
	if err := soaphlp.ParseFault(nil); err == nil {
		t.Fatal("ParseFault(nil) = nil, want error")
	}
	if err := soaphlp.ParseFault(&http.Response{}); err == nil {
		t.Fatal("ParseFault with nil body = nil, want error")
	}
}

func TestNewTransportNil(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<Envelope><Body><OK/></Body></Envelope>`)
	}))
	defer srv.Close()

	req, err := http.NewRequest("GET", srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := soaphlp.NewTransport(nil).RoundTrip(req)
	if err != nil {
		t.Fatalf("RoundTrip: %v", err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
}

func TestRoundTripSurfacesParseError(t *testing.T) {
	rt := soaphlp.NewTransport(roundTripFunc(func(*http.Request) (*http.Response, error) {
		return response(`<a><b></a>`), nil
	}))
	if _, err := rt.RoundTrip(httptest.NewRequest("POST", "http://example.invalid", nil)); err == nil {
		t.Fatal("RoundTrip = nil, want a parse error")
	}
}

// TestCallWritesResponseSynchronously ensures the caller's writer is fully
// written before Call returns.
func TestCallWritesResponseSynchronously(t *testing.T) {
	const respBody = `<?xml version="1.0"?><Envelope><Body><OK>payload</OK></Body></Envelope>`
	cl := soaphlp.NewClient("http://example.invalid", "", doerFunc(func(*http.Request) (*http.Response, error) {
		return response(respBody), nil
	}))

	var w bytes.Buffer
	dec, err := cl.Call(context.Background(), &w, "m", strings.NewReader("<req/>"))
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	if dec == nil {
		t.Fatal("Call returned a nil decoder")
	}
	if got := w.String(); got != respBody {
		t.Fatalf("writer = %q, want the complete %q", got, respBody)
	}
}

// TestCallRequestBodyNotReused is the regression test for reusing the request
// buffer: the first request body must keep its own payload even after a second
// call has been made.
func TestCallRequestBodyNotReused(t *testing.T) {
	var mu sync.Mutex
	var reqs []*http.Request
	cl := soaphlp.NewClient("http://example.invalid", "", doerFunc(func(req *http.Request) (*http.Response, error) {
		mu.Lock()
		reqs = append(reqs, req)
		mu.Unlock()
		return response(`<Envelope><Body/></Envelope>`), nil
	}))

	const n = 4096
	first := strings.Repeat("A", n)
	second := strings.Repeat("B", n)
	ctx := context.Background()
	if _, err := cl.Call(ctx, io.Discard, "m", strings.NewReader(first)); err != nil {
		t.Fatalf("first Call: %v", err)
	}
	if _, err := cl.Call(ctx, io.Discard, "m", strings.NewReader(second)); err != nil {
		t.Fatalf("second Call: %v", err)
	}
	if len(reqs) != 2 {
		t.Fatalf("got %d requests, want 2", len(reqs))
	}

	got := readAll(t, reqs[0].Body)
	if !strings.Contains(got, first) {
		t.Fatalf("first request lost its payload (buffer reused)")
	}
	if strings.Contains(got, second) {
		t.Fatalf("first request contains the second call's payload (buffer reused)")
	}
}

func TestFindBodyNilHeader(t *testing.T) {
	const body = `<?xml version="1.0"?><Envelope><Body><X/></Body></Envelope>`
	dec, err := soaphlp.FindBody(nil, strings.NewReader(body))
	if err != nil {
		t.Fatalf("FindBody: %v", err)
	}
	var v struct {
		XMLName xml.Name
	}
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if v.XMLName.Local != "X" {
		t.Fatalf("decoded %q, want X", v.XMLName.Local)
	}
}
