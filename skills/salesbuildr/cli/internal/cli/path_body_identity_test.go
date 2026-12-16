// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProductUpsertBodyIdentity(t *testing.T) {
	withTempLearnHome(t)
	for _, tc := range []struct {
		set  bool
		want string
	}{{false, "from-path"}, {true, "from-flag"}} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			var body map[string]any
			if req.Method != http.MethodPut || req.URL.Path != "/product/ext/from-path" || json.NewDecoder(req.Body).Decode(&body) != nil || body["externalIdentifier"] != tc.want {
				t.Errorf("request %s %s with body %v", req.Method, req.URL.Path, body)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("{}"))
		}))
		t.Setenv("SALESBUILDR_BASE_URL", srv.URL)
		t.Setenv("SALESBUILDR_API_KEY", "fixture")
		args := []string{"product", "public-upsert-by-external-identifier", "from-path", "--json"}
		if tc.set {
			args = append(args, "--external-identifier-2", tc.want)
		}
		_, _, err := runRootArgs(t, args...)
		srv.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
}
