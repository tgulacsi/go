// Copyright 2026 Tamás Gulácsi.
// Copyright 2015 Kyle Wolfe.

// Copied from https://github.com/kylewolfe/soaptrip/blame/master/soaptrip.go
package soaphlp

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// NewTransport returns a new SoapRoundTripper from an existing http.RoundTripper.
// If rt is nil, http.DefaultTransport is used.
func NewTransport(rt http.RoundTripper) http.RoundTripper {
	if rt == nil {
		rt = http.DefaultTransport
	}
	return &RoundTripper{rt}
}

// SoapRoundTripper is a wrapper for an existing http.RoundTripper
type RoundTripper struct {
	rt http.RoundTripper
}

// RoundTrip will call the original http.RoundTripper. Upon an error of the original RoundTripper it will return,
// otherwise it will copy the response body and attempt to parse it for a fault. If one is found a SoapFault
// will be returned as the error.
func (st *RoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	// call original round tripper
	resp, err := st.rt.RoundTrip(req)

	// return on error
	if err != nil {
		return nil, err
	}

	// parse resp for soap faults
	if err = ParseFault(resp); err != nil {
		// A RoundTripper must not return a response together with an error.
		// ParseFault restored resp.Body, so close it before dropping resp.
		if resp.Body != nil {
			resp.Body.Close()
		}
		return nil, err
	}

	return resp, nil
}

// ParseFault attempts to parse a Soap Fault from an http.Response. If a fault is found, it will return an error
// of type SoapFault, otherwise it will return nil
func ParseFault(resp *http.Response) error {
	if resp == nil || resp.Body == nil {
		return errors.New("soaphlp: nil response body")
	}
	var buf bytes.Buffer
	origBody := resp.Body
	// Give the caller back the full body: buf holds everything read so far,
	// origBody the not-yet-read remainder. Doing this on every return path
	// keeps the reconstructed stream exact even when decoding fails early.
	defer func() {
		resp.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(buf.Bytes()), origBody), origBody}
	}()

	d := xml.NewDecoder(io.TeeReader(origBody, &buf))

	var start xml.StartElement
	fault := &Fault{Response: resp}
	var found bool

	// iterate through the tokens
	for {
		tok, err := d.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return fmt.Errorf("parse fault: %w", err)
		}

		// switch on token type
		switch t := tok.(type) {
		case xml.StartElement:
			start = t.Copy()
		case xml.EndElement:
			start = xml.StartElement{}
		case xml.CharData:
			// https://www.techtarget.com/whatis/definition/SOAP-fault
			// fault was found, capture the values and mark as found
			switch strings.ToLower(start.Name.Local) {
			case "faultcode", "code":
				found = true
				fault.Code = string(t)
			case "faultstring", "reason":
				found = true
				fault.Reason = string(t)
			case "faultactor", "role":
				found = true
				fault.Actor = string(t)
			case "detail":
				found = true
				fault.Detail = string(t)
			}
		}
	}

	if found {
		fault.Response = resp
		return fault
	}

	return nil
}
