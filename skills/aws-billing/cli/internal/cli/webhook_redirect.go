// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"net/http"
	"net/url"
)

// Sanitize Location before http.Client parses it. CheckRedirect alone runs
// too late for a malformed Location. Keep the connector's outbound transport.
type webhookRedirectTransport struct{ inner http.RoundTripper }

func (t webhookRedirectTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	inner := t.inner
	if inner == nil {
		inner = http.DefaultTransport
	}
	resp, err := inner.RoundTrip(req)
	if err != nil || resp.StatusCode < 300 || resp.StatusCode >= 400 {
		return resp, err
	}
	loc := resp.Header.Get("Location")
	if loc != "" {
		display := "(redacted)"
		if u, err := url.Parse(loc); err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" {
			display = u.Scheme + "://" + u.Host
		}
		resp.Header.Set("Location", display)
	}
	return resp, nil
}
