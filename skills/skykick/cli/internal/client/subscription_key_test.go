// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"skykick-pp-cli/internal/config"
)

func TestSubscriptionKeyResourceOrigins(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	const origin = "https://192.0.2.1"
	c := New(&config.Config{BaseURL: origin, ClientSecret: "fixture-key", AccessToken: "fixture-token"}, time.Second, 0)
	initial := httptest.NewRequest(http.MethodGet, origin+"/resource", nil)
	for _, tc := range []struct {
		target string
		keep   bool
	}{
		{origin + ":443/next", true},
		{origin + ":444/next", false},
		{"https://192.0.2.2/next", false},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.target, nil)
		c.setSubscriptionKey(req)
		if (req.Header.Get("Ocp-Apim-Subscription-Key") == "fixture-key") != tc.keep {
			t.Error("subscription key on initial resource request disagrees with origin")
		}
		// Exercise the installed redirect policy on an in-memory request.
		req.Header.Set("Ocp-Apim-Subscription-Key", "fixture-key")
		if err := c.HTTPClient.CheckRedirect(req, []*http.Request{initial}); err != nil {
			t.Fatal("could not evaluate redirect policy")
		}
		if (req.Header.Get("Ocp-Apim-Subscription-Key") == "fixture-key") != tc.keep {
			t.Error("subscription key on redirected request disagrees with origin")
		}
	}
}
