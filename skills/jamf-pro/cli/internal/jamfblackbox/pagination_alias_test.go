// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package jamfblackbox

import (
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"testing"
)

func TestComputersPreviewPageSizeAliases(t *testing.T) {
	keys := []string{"size", "pagesize", "page-size"}
	for _, key := range keys {
		t.Run(key, func(t *testing.T) {
			srv := echoServer(t)
			const path = "/api/preview/computers"
			srv.pages = map[string]string{path + "?page=": `{"results":[1,2],"totalCount":3}`, path + "?page=1": `{"results":[3],"totalCount":3}`}
			srv.honest.Store(true)
			env := newEnv(t, srv, true)
			out := env.run(t, "computers-preview", "--"+key, "2", "--all", "--json", "--no-cache", "--data-source", "live")
			var page struct{ Results []int }
			if json.NewDecoder(strings.NewReader(out)).Decode(&page) != nil || !slices.Equal(page.Results, []int{1, 2, 3}) {
				t.Fatalf("incomplete rows: %s", out)
			}
			srv.mu.Lock()
			heard := srv.heard.String()
			srv.mu.Unlock()
			var pages []string
			for _, line := range strings.Split(heard, "\n") {
				if !strings.HasPrefix(line, path+"?") {
					continue
				}
				u, err := url.ParseRequestURI(line)
				if err != nil {
					t.Fatal(err)
				}
				q := u.Query()
				pages = append(pages, q.Get("page"))
				for _, k := range keys {
					if k == key {
						if !slices.Equal(q[k], []string{"2"}) {
							t.Fatalf("wrong %s in %s", k, u)
						}
					} else if q.Has(k) {
						t.Fatalf("extra %s in %s", k, u)
					}
				}
			}
			if !slices.Equal(pages, []string{"", "1"}) {
				t.Fatalf("upstream pages %q", pages)
			}
		})
	}
}
