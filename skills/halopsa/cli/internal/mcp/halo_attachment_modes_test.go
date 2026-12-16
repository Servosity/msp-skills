// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestHaloAttachmentUploadModes(t *testing.T) {
	const content = "fixture attachment bytes"
	type upload struct{ method, path, name, content string }
	requests := make(chan upload, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		file, header, err := r.FormFile("file")
		if err != nil {
			t.Errorf("multipart file: %v", err)
			http.Error(w, "missing file", 400)
			return
		}
		defer file.Close()
		b, err := io.ReadAll(file)
		if err != nil {
			t.Error(err)
		}
		requests <- upload{r.Method, r.URL.Path, header.Filename, string(b)}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":1}`)
	}))
	defer srv.Close()
	requestContractConfig(t, srv.URL)
	root := t.TempDir()
	const name = "fixture.txt"
	if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ mode, root, value string }{
		{"inline", "", base64.StdEncoding.EncodeToString([]byte(content))},
		{"directory", root, name},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			t.Setenv(mcpUploadRootEnvVar, tc.root)
			args := map[string]any{"endpoint_id": "attachment.create-image", "params": map[string]any{"file": tc.value, "file_filename": name}}
			result, err := handleCodeOrchExecute(context.Background(), requestContractCall(args))
			preview := requestContractResultJSON(t, result, err)
			if preview["confirmation_required"] != true {
				t.Fatalf("missing confirmation: %v", preview)
			}
			select {
			case <-requests:
				t.Fatal("preview sent a request")
			default:
			}
			args["confirm"] = true
			result, err = handleCodeOrchExecute(context.Background(), requestContractCall(args))
			if err != nil || result == nil || result.IsError {
				t.Fatalf("upload failed: %#v %v", result, err)
			}
			select {
			case got := <-requests:
				if want := (upload{http.MethodPost, "/Attachment/image", name, content}); got != want {
					t.Fatalf("got %#v, want %#v", got, want)
				}
			default:
				t.Fatal("no upload reached the recorder")
			}
		})
	}
}
