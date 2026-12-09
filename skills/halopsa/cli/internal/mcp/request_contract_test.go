// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"halopsa-pp-cli/internal/mcp/bound"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
)

func requestContractCall(args map[string]any) mcplib.CallToolRequest {
	var req mcplib.CallToolRequest
	req.Params.Arguments = args
	return req
}

func requestContractResultJSON(t *testing.T, result *mcplib.CallToolResult, err error) map[string]any {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if result == nil || result.IsError || len(result.Content) == 0 {
		t.Fatalf("unexpected MCP result: %#v", result)
	}
	text, ok := result.Content[0].(mcplib.TextContent)
	if !ok {
		t.Fatalf("expected text metadata, got %T", result.Content[0])
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(text.Text), &out); err != nil {
		t.Fatalf("metadata JSON: %v: %s", err, text.Text)
	}
	return out
}

func requestContractSearch(t *testing.T, query, id string) map[string]any {
	t.Helper()
	result, err := handleCodeOrchSearch(context.Background(), requestContractCall(map[string]any{"query": query, "limit": float64(10)}))
	payload := requestContractResultJSON(t, result, err)
	results, ok := payload["results"].([]any)
	if !ok {
		t.Fatalf("search has no results array: %#v", payload)
	}
	for _, raw := range results {
		item := raw.(map[string]any)
		if item["endpoint_id"] == id {
			return item
		}
	}
	t.Fatalf("search %q did not find %s: %#v", query, id, results)
	return nil
}

func requestContractProperty(t *testing.T, schema map[string]any, wireName string) map[string]any {
	t.Helper()
	props, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("missing JSON Schema properties: %#v", schema)
	}
	for name, raw := range props {
		p, ok := raw.(map[string]any)
		if ok && (name == wireName || p["x-wire-name"] == wireName) {
			return p
		}
	}
	t.Fatalf("missing property %q: %#v", wireName, props)
	return nil
}

func requestContractSchema(t *testing.T, metadata map[string]any) map[string]any {
	t.Helper()
	schema, ok := metadata["params_schema"].(map[string]any)
	if !ok || schema["type"] != "object" {
		t.Fatalf("endpoint metadata must expose an object params_schema: %#v", metadata)
	}
	return schema
}

// Issue #351: discovery must explain the same named endpoint that execute sends.
func TestRequestContractSearchDescribesNamedWrite(t *testing.T) {
	const endpoint = "chat-message.create-chatmessage"
	base := requestContractSearch(t, "chatmessage typing", endpoint)
	withField := requestContractSearch(t, "chatmessage typing"+" "+"sender_id", endpoint)
	if withField["score"].(float64) <= base["score"].(float64) {
		t.Errorf("request field did not contribute to discovery score: base=%v field=%v", base["score"], withField["score"])
	}
	schema := requestContractSchema(t, withField)
	requestContractRequired(t, schema, "chat_id", "sender_id")
	fields := map[string]string{"chat_id": "string", "sender_id": "string"}
	for name, typ := range fields {
		p := requestContractProperty(t, schema, name)
		if p["type"] != typ || p["x-location"] != "body" {
			t.Errorf("%s: want type=%s location=body, got %#v", name, typ, p)
		}
	}

}

func requestContractRequired(t *testing.T, schema map[string]any, names ...string) {
	t.Helper()
	required, _ := schema["required"].([]any)
	for _, name := range names {
		found := false
		for _, value := range required {
			if value == name {
				found = true
			}
		}
		if !found {
			t.Errorf("required field %q missing from %v", name, required)
		}
	}
}

func TestRequestContractShortTermsDoNotMatchEverything(t *testing.T) {
	result, err := handleCodeOrchSearch(context.Background(), requestContractCall(map[string]any{"query": "is the and"}))
	payload := requestContractResultJSON(t, result, err)
	if payload["count"] != float64(0) {
		t.Fatalf("short terms must not create search noise: %#v", payload)
	}
}

func TestRequestContractSearchDescribesGET(t *testing.T) {
	metadata := requestContractSearch(t, "chat message list", "chat-message.list")
	p := requestContractProperty(t, requestContractSchema(t, metadata), "chat_id")
	if p["x-location"] != "query" {
		t.Fatalf("wrong GET parameter location: %#v", p)
	}
}

func requestContractConfig(t *testing.T, baseURL string) {
	t.Helper()
	dir := t.TempDir()
	const prefix = "HALOPSA"
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(name, prefix+"_") || strings.HasPrefix(name, "PRINTING_PRESS_") {
			t.Setenv(name, "")
		}
	}
	t.Setenv("HOME", dir)
	t.Setenv(prefix+"_HOME", dir)
	t.Setenv(prefix+"_NO_CONFIG_WRITE", "true")
	configPath := filepath.Join(dir, "config.toml")
	configText := fmt.Sprintf("base_url = %q\naccess_token = %q\ntoken_expiry = 2099-01-01T00:00:00Z\n", baseURL, "contract-test-token")

	if err := os.WriteFile(configPath, []byte(configText), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(prefix+"_CONFIG", configPath)
	t.Setenv(prefix+"_BASE_URL", baseURL)
}

// This drives the real handler and client against a local API fixture. It
// exercises serialization and authentication without writing to a tenant.
func TestRequestContractExecuteNamedWriteOnWire(t *testing.T) {
	const bodyJSON = `{"chat_id":"fixture-chat","sender_id":"fixture-sender","_stopped":false}`
	var expected map[string]any
	if err := json.Unmarshal([]byte(bodyJSON), &expected); err != nil {
		t.Fatal(err)
	}
	received := make(chan struct{}, 1)
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received <- struct{}{}
		if r.Method != http.MethodPost || r.URL.Path != "/ChatMessage/IsTyping" {
			t.Errorf("request route: %s %s", r.Method, r.URL)
		}
		if r.URL.RawQuery != "" {
			t.Errorf("body fields leaked into query: %s", r.URL.RawQuery)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer contract-test-token" {
			t.Errorf("authentication lost: header=%q", got)
		}

		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		var actual map[string]any
		if err := json.Unmarshal(raw, &actual); err != nil {
			t.Errorf("body must be JSON object, got %s (%v)", raw, err)
		}
		if !reflect.DeepEqual(actual, expected) {
			t.Errorf("wire body differs: got %s want %s", raw, bodyJSON)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"fixture":true}`))
	}))
	defer fixture.Close()
	requestContractConfig(t, fixture.URL)
	var params map[string]any
	_ = json.Unmarshal([]byte(bodyJSON), &params)

	preview, err := handleCodeOrchExecute(context.Background(), requestContractCall(map[string]any{"endpoint_id": "chat-message.create-chatmessage", "params": params}))
	if err != nil || preview == nil || preview.IsError {
		t.Fatalf("unconfirmed execute failed: result=%#v err=%v", preview, err)
	}
	details := requestContractResultJSON(t, preview, err)
	if details["confirmation_required"] != true || details["preview"] != true || details["endpoint_id"] != "chat-message.create-chatmessage" {
		t.Fatalf("missing confirmation preview: %v", details)
	}
	select {
	case <-received:
		t.Fatal("an unconfirmed write reached the fixture; it must stay a preview")
	default:
	}
	result, err := handleCodeOrchExecute(context.Background(), requestContractCall(map[string]any{"endpoint_id": "chat-message.create-chatmessage", "params": params, "confirm": true}))
	if err != nil || result == nil || result.IsError {
		t.Fatalf("execute failed: result=%#v err=%v", result, err)
	}
	select {
	case <-received:
	default:
		t.Fatal("execute did not reach the local fixture")
	}
}

func TestRequestContractExecuteAdvertisedGETBindings(t *testing.T) {
	received := make(chan struct{}, 1)
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received <- struct{}{}
		if r.Method != http.MethodGet || r.URL.Path != "/ChatMessage" {
			t.Errorf("GET route: %s %s", r.Method, r.URL)
		}
		expectedQuery := map[string][]string{"chat_id": {"fixture-chat"}}
		if !reflect.DeepEqual(map[string][]string(r.URL.Query()), expectedQuery) {
			t.Errorf("query alias not resolved: got %v want %v", r.URL.Query(), expectedQuery)
		}
		raw, _ := io.ReadAll(r.Body)
		if len(raw) != 0 {
			t.Errorf("GET sent a body: %s", raw)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"fixture":true}`))
	}))
	defer fixture.Close()
	requestContractConfig(t, fixture.URL)
	params := map[string]any{"chat-id": "fixture-chat"}
	result, err := handleCodeOrchRead(context.Background(), requestContractCall(map[string]any{"endpoint_id": "chat-message.list", "params": params}))
	if err != nil || result == nil || result.IsError {
		t.Fatalf("GET execute failed: result=%#v err=%v", result, err)
	}
	select {
	case <-received:
	default:
		t.Fatal("GET did not reach the local fixture")
	}
}

func TestRequestContractExecuteNamedArrayBody(t *testing.T) {
	const endpoint = "actions.create"
	received := make(chan struct{}, 1)
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received <- struct{}{}
		if r.Method != http.MethodPost || r.URL.Path != "/Actions" {
			t.Errorf("array endpoint route: %s %s", r.Method, r.URL)
		}
		raw, _ := io.ReadAll(r.Body)
		var actual, expected any
		_ = json.Unmarshal([]byte(`[{"ticket_id":42,"note":"fixture"}]`), &expected)
		if err := json.Unmarshal(raw, &actual); err != nil {
			t.Error(err)
		}
		if !reflect.DeepEqual(actual, expected) {
			t.Errorf("array body changed: got %s", raw)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"fixture":true}`))
	}))
	defer fixture.Close()
	requestContractConfig(t, fixture.URL)
	var body []any
	_ = json.Unmarshal([]byte(`[{"ticket_id":42,"note":"fixture"}]`), &body)
	preview, err := handleCodeOrchExecute(context.Background(), requestContractCall(map[string]any{"endpoint_id": endpoint, "params": map[string]any{"body": body}}))
	if err != nil || preview == nil || preview.IsError {
		t.Fatalf("unconfirmed array execute failed: %#v %v", preview, err)
	}
	details := requestContractResultJSON(t, preview, err)
	if details["confirmation_required"] != true || details["preview"] != true || details["endpoint_id"] != endpoint {
		t.Fatalf("missing confirmation preview: %v", details)
	}
	select {
	case <-received:
		t.Fatal("an unconfirmed write reached the fixture; it must stay a preview")
	default:
	}
	result, err := handleCodeOrchExecute(context.Background(), requestContractCall(map[string]any{"endpoint_id": endpoint, "params": map[string]any{"body": body}, "confirm": true}))
	if err != nil || result == nil || result.IsError {
		t.Fatalf("array execute failed: %#v %v", result, err)
	}
	select {
	case <-received:
	default:
		t.Fatal("array request did not reach fixture")
	}
}

func TestHaloOversizeConfirmationKeepsDecision(t *testing.T) {
	requestContractConfig(t, "http://127.0.0.1:1")
	t.Setenv(mcpUploadRootEnvVar, "")
	content := strings.Repeat("QUJD", bound.MaxBytes/4+1)
	for _, tc := range []struct {
		id     string
		params map[string]any
	}{
		{"attachment.create-image", map[string]any{"file": content, "file_filename": "invoice.pdf"}},
		{"chat-message.create-chatmessage", map[string]any{"chat_id": content}},
	} {
		result, err := handleCodeOrchExecute(context.Background(), requestContractCall(map[string]any{"endpoint_id": tc.id, "params": tc.params}))
		details := requestContractResultJSON(t, result, err)
		text := mcpTextContent(t, result)
		if len(text) > bound.MaxBytes || strings.Contains(text, "QUJD") || details["preview"] != true || details["confirmation_required"] != true || details["endpoint_id"] != tc.id {
			t.Fatalf("invalid confirmation for %s: %.220s", tc.id, text)
		}
		if tc.id == "attachment.create-image" && !strings.Contains(text, "invoice.pdf") {
			t.Fatal("lost upload filename")
		}
	}
}

func TestHaloPublishProfilesReadOnlyRoutes(t *testing.T) {
	t.Setenv("HALOPSA_MCP_READ_ONLY", "1")
	for _, tc := range []struct {
		id      string
		blocked bool
	}{
		{"publish-profiles.list", false}, {"publish-profiles.get", false}, {"publish-profiles.create", true}, {"publish-profiles.delete", true},
	} {
		ep := findCodeOrchEndpoint(tc.id)
		if ep == nil || codeOrchRefuseForReadOnlySwitch(ep, ep.Method, false) != tc.blocked || codeOrchResolvedNeedsConfirm(ep, ep.Method, ep.Path, nil) != tc.blocked {
			t.Fatalf("incorrect read-only classification for %s", tc.id)
		}
	}
}
