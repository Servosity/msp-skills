// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestCompaniesCLIPageContinuation(t *testing.T) {
	withTempLearnHome(t)
	tok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"access_token":"fixture","expires_in":3600}`))
	}))
	t.Cleanup(tok.Close)
	pages := make(chan string, 2)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/v1/companies" || q.Get("city") != "Demo" || q.Get("size") != "3" {
			t.Errorf("unexpected request %s", r.URL)
		}
		number := 0
		if p := q.Get("page"); p != "" {
			var err error
			number, err = strconv.Atoi(p)
			if err != nil {
				t.Errorf("invalid page %q", p)
			}
		}
		pages <- strconv.Itoa(number)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"content":[{"id":"row-%d"}],"page":{"number":%d,"size":3,"totalElements":2,"totalPages":2}}`, number, number)
	}))
	t.Cleanup(api.Close)
	t.Setenv("PAX8_TOKEN_URL", tok.URL+"/oauth/token")
	t.Setenv("PAX8_BASE_URL", api.URL+"/v1")
	t.Setenv("PAX8_CLIENT_ID", "fixture-client")
	t.Setenv("PAX8_CLIENT_SECRET", "fixture-secret")
	t.Setenv("PAX8_NO_CONFIG_WRITE", "1")
	args := []string{"companies", "find", "--json", "--data-source", "live", "--city", "Demo", "--size", "3"}
	for page := 0; page < 2; page++ {
		out, _, err := runRootArgs(t, args...)
		if err != nil {
			t.Fatal(err)
		}
		var result struct {
			Rows []struct {
				ID string `json:"id"`
			} `json:"results"`
			Meta struct {
				HasMore *bool `json:"has_more"`
				Next    *int  `json:"next_page"`
				Total   int   `json:"total_elements"`
			} `json:"meta"`
		}
		if err = json.Unmarshal([]byte(out), &result); err != nil {
			t.Fatal(err)
		}
		if len(result.Rows) != 1 || result.Rows[0].ID != "row-"+strconv.Itoa(page) || result.Meta.Total != 2 || result.Meta.HasMore == nil || *result.Meta.HasMore != (page == 0) {
			t.Fatalf("page %d: %s", page, out)
		}
		if page == 0 {
			if result.Meta.Next == nil || *result.Meta.Next != 1 {
				t.Fatalf("missing continuation: %s", out)
			}
			args = append(args, "--page", strconv.Itoa(*result.Meta.Next))
		} else if result.Meta.Next != nil {
			t.Fatalf("terminal continuation: %s", out)
		}
		select {
		case got := <-pages:
			if got != strconv.Itoa(page) {
				t.Fatalf("requested %s for page %d", got, page)
			}
		default:
			t.Fatal("no API request")
		}
	}
}
