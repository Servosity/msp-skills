// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCouponProductFamilyUsesPath(t *testing.T) {
	withTempLearnHome(t)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, ""},
		{[]string{"--coupon-code", "fixture"}, "527890"},
		{[]string{"--coupon-code", "fixture", "--coupon-product-family-id", "explicit"}, "explicit"},
	} {
		seen := make(chan map[string]any, 1)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			var body map[string]any
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			seen <- body
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("{}"))
		}))
		t.Setenv("MAXIO_BASE_URL", srv.URL)
		t.Setenv("MAXIO_API_KEY", "maxio-coupon-loopback-test-key-3879")
		args := append([]string{"product-families", "coupons", "update", "527890", "67", "--json"}, tc.args...)
		_, _, err := runRootArgs(t, args...)
		srv.Close()
		if err != nil {
			t.Fatal(err)
		}
		select {
		case body := <-seen:
			if tc.want == "" && body["coupon"] == nil {
				continue
			}
			coupon, ok := body["coupon"].(map[string]any)
			if !ok || coupon["product_family_id"] != tc.want {
				t.Fatalf("expected family %q, got %+v", tc.want, body)
			}
		default:
			t.Fatal("the update did not reach the fixture")
		}
	}
}
