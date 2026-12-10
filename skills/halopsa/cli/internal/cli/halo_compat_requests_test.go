// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func configureHaloFixture(t *testing.T, base string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("HALOPSA_HOME", home)
	t.Setenv("HALOPSA_BASE_URL", base)
	p := filepath.Join(home, "config.toml")
	if err := os.WriteFile(p, []byte(fmt.Sprintf("base_url = %q\naccess_token = %q\ntoken_expiry = 2099-01-01T00:00:00Z\n", base, "fixture-token")), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HALOPSA_CONFIG", p)
}

// The archived AnalyzerProfile schema declares these 24 legacy string flags int32.
var haloLegacyReportIDFlags = []string{
	"apiquery-id",
	"asset-id",
	"client-id",
	"consignment-id",
	"contract-id",
	"csv-attachment-id",
	"datasource-id",
	"forecast-id",
	"group-id",
	"id",
	"invoice-id",
	"json-attachment-id",
	"local-library-id",
	"online-datasource-id",
	"online-id",
	"pdf-attachment-id",
	"pdftemplate-id",
	"purchase-order-id",
	"quote-id",
	"sales-order-id",
	"sqlid",
	"systemreportid",
	"ticket-id",
	"xls-attachment-id",
}

func TestReportWritableLegacyFieldsReachVendor(t *testing.T) {
	for _, tc := range []struct{ command, path string }{{"create-bookmark", "/Report/Bookmark"}, {"create-createpdf", "/Report/CreatePDF"}} {
		t.Run(tc.command, func(t *testing.T) {
			count := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				count++
				if r.Method != "POST" || !strings.EqualFold(r.URL.Path, tc.path) {
					t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
				}
				var body struct {
					PDFTemplate struct {
						Report map[string]json.RawMessage `json:"report"`
					} `json:"pdftemplate"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if string(body.PDFTemplate.Report["name"]) != `"fixture report"` || string(body.PDFTemplate.Report["_canupdate"]) != "false" || string(body.PDFTemplate.Report["id"]) != "0" || string(body.PDFTemplate.Report["access_control"]) != `[{"id":4}]` {
					t.Errorf("unexpected report fields: %v", body.PDFTemplate.Report)
				}
				for _, flag := range haloLegacyReportIDFlags {
					wire := strings.ReplaceAll(flag, "-", "_")
					want := "42"
					switch flag {
					case "id":
						want = "0"
					case "ticket-id":
						want = "-2147483648"
					case "asset-id":
						want = "2147483647"
					}
					if got := string(body.PDFTemplate.Report[wire]); got != want {
						t.Errorf("report.%s = %s, want JSON number %s", wire, got, want)
					}
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `{"id":1}`)
			}))
			defer srv.Close()
			configureHaloFixture(t, srv.URL)
			cmd := RootCmd()
			args := []string{"report", tc.command, "--pdftemplate-report-name", "fixture report", "--pdftemplate-report-canupdate=false", "--pdftemplate-report-access-control", `[{"id":4}]`}
			for _, flag := range haloLegacyReportIDFlags {
				value := "+0042"
				switch flag {
				case "id":
					value = "0"
				case "ticket-id":
					value = "-2147483648"
				case "asset-id":
					value = "2147483647"
				}
				args = append(args, "--pdftemplate-report-"+flag+"="+value)
			}
			// The individual flags also take precedence when the parent object comes last.
			args = append(args, "--pdftemplate-report", `{"id":21,"ticket_id":9}`)
			cmd.SetArgs(args)
			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			for _, invalid := range []struct{ flag, value string }{
				{"id", "2147483648"}, {"ticket-id", "-2147483649"}, {"id", "4.2"}, {"id", "field"}, {"id", ""}, {"charttype", "2147483648"},
			} {
				cmd := RootCmd()
				cmd.SilenceUsage = true
				cmd.SilenceErrors = true
				cmd.SetArgs([]string{"report", tc.command, "--pdftemplate-report-" + invalid.flag + "=" + invalid.value})
				if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "pdftemplate-report-"+invalid.flag) {
					t.Fatalf("invalid %s accepted or not identified: %v", invalid.flag, err)
				}
			}
			if count != 1 {
				t.Fatalf("vendor requests = %d", count)
			}
		})
	}
}
func TestLapSafeCommandsSendOnlyConfirmedLiveActions(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.Method != "GET" {
			t.Error(r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[]`)
	}))
	defer srv.Close()
	configureHaloFixture(t, srv.URL)
	run := func(args ...string) error {
		cmd := RootCmd()
		cmd.SetArgs(append([]string{"lap-safe"}, args...))
		return cmd.Execute()
	}
	_ = run("list", "--data-source", "local")
	for _, action := range []string{"cancel", "complete"} {
		if err := run(action); err == nil {
			t.Errorf("unconfirmed %s succeeded", action)
		}
		if err := run(action, "--data-source", "local", "--yes"); err == nil {
			t.Errorf("local %s succeeded", action)
		}
	}
	if len(paths) != 0 {
		t.Fatalf("local or unconfirmed request reached vendor: %v", paths)
	}
	for _, args := range [][]string{{"list", "--data-source", "live"}, {"cancel", "--yes"}, {"complete", "--yes"}} {
		if err := run(args...); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(paths, []string{"/LapSafe/Get", "/LapSafe/Cancel", "/LapSafe/Complete"}) {
		t.Fatalf("wire routes %v", paths)
	}
}
