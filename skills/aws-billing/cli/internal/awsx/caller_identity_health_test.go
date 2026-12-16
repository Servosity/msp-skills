// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package awsx

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sts"
)

func TestCallerIdentityRejectsNonSTSResponse(t *testing.T) {
	for _, tc := range []struct {
		name, contentType, body string
		status                  int
		success                 bool
	}{
		{"identity", "text/xml", "<GetCallerIdentityResponse><GetCallerIdentityResult><Account>111111111111</Account><Arn>arn:aws:iam::111111111111:user/fixture</Arn></GetCallerIdentityResult></GetCallerIdentityResponse>", 200, true},
		{"html", "text/html", "<html><title>Just a moment</title></html>", 200, false},
		{"forbidden", "text/html", "<html><title>Just a moment</title></html>", 403, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", tc.contentType)
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			sdk := sts.New(sts.Options{Region: "us-east-1", BaseEndpoint: aws.String(srv.URL), Credentials: aws.AnonymousCredentials{}, HTTPClient: srv.Client()})
			c := Client{STS: sdk}
			account, arn, err := c.CallerIdentity(t.Context())
			if (err == nil) != tc.success || (tc.success && (account != "111111111111" || arn == "")) {
				t.Fatalf("account %q, ARN %q, error %v", account, arn, err)
			}
		})
	}
}
