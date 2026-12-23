package storage

import (
	"bytes"
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestS3AdapterSigV4RoundTrip(t *testing.T) {
	var mu sync.Mutex
	objects := map[string][]byte{}
	var seenAuthHeaders []string

	mockS3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		amzDate := r.Header.Get("X-Amz-Date")
		payloadHash := r.Header.Get("X-Amz-Content-Sha256")
		if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=AKIA_TEST/") || !strings.Contains(auth, "Signature=") {
			http.Error(w, "missing or invalid SigV4 header", http.StatusForbidden)
			return
		}
		if amzDate == "" || payloadHash == "" {
			http.Error(w, "missing x-amz headers", http.StatusBadRequest)
			return
		}

		mu.Lock()
		seenAuthHeaders = append(seenAuthHeaders, auth)
		mu.Unlock()

		// Path-style URL: /<bucket>/<key...>
		trimmed := strings.TrimPrefix(r.URL.Path, "/")
		parts := strings.SplitN(trimmed, "/", 2)
		if parts[0] != "naviserver-backups" {
			http.Error(w, "unknown bucket", http.StatusNotFound)
			return
		}
		key := ""
		if len(parts) == 2 {
			key = parts[1]
		}

		switch r.Method {
		case http.MethodPut:
			data, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			mu.Lock()
			objects[key] = data
			mu.Unlock()
			w.WriteHeader(http.StatusOK)

		case http.MethodGet:
			if r.URL.Query().Get("list-type") == "2" {
				prefix := r.URL.Query().Get("prefix")
				type item struct {
					Key          string `xml:"Key"`
					Size         int64  `xml:"Size"`
					LastModified string `xml:"LastModified"`
				}
				type resp struct {
					XMLName  xml.Name `xml:"ListBucketResult"`
					Contents []item   `xml:"Contents"`
				}
				var out resp
				mu.Lock()
				for k, v := range objects {
					if prefix == "" || strings.HasPrefix(k, prefix) {
						out.Contents = append(out.Contents, item{
							Key:          k,
							Size:         int64(len(v)),
							LastModified: time.Now().UTC().Format(time.RFC3339),
						})
					}
				}
				mu.Unlock()
				w.Header().Set("Content-Type", "application/xml")
				_ = xml.NewEncoder(w).Encode(out)
				return
			}

			mu.Lock()
			data, ok := objects[key]
			mu.Unlock()
			if !ok {
				http.Error(w, "not found", http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "application/zip")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)

		case http.MethodDelete:
			mu.Lock()
			delete(objects, key)
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)

		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))
	defer mockS3.Close()

	adapter, err := NewS3Adapter(Config{
		Provider:        ProviderS3,
		Endpoint:        mockS3.URL,
		Region:          "auto",
		Bucket:          "naviserver-backups",
		Prefix:          "prod/worlds",
		AccessKeyID:     "AKIA_TEST",
		SecretAccessKey: "SUPER_SECRET_KEY",
		UsePathStyle:    true,
	})
	if err != nil {
		t.Fatalf("NewS3Adapter: %v", err)
	}
	adapter.SetHTTPClient(mockS3.Client())

	ctx := context.Background()
	if err := adapter.TestConnectivity(ctx); err != nil {
		t.Fatalf("TestConnectivity failed: %v", err)
	}

	payload := []byte("PK\x03\x04fake-zip-backup-data")
	if err := adapter.Upload(ctx, "world-1.zip", bytes.NewReader(payload), int64(len(payload))); err != nil {
		t.Fatalf("Upload failed: %v", err)
	}

	items, err := adapter.List(ctx, "")
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(items) != 1 || items[0].Key != "world-1.zip" || items[0].Size != int64(len(payload)) {
		t.Fatalf("unexpected List result: %+v", items)
	}

	rc, size, err := adapter.Download(ctx, "world-1.zip")
	if err != nil {
		t.Fatalf("Download failed: %v", err)
	}
	downloaded, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}
	if !bytes.Equal(downloaded, payload) || size != int64(len(payload)) {
		t.Fatalf("downloaded payload mismatch: got %q (size %d)", downloaded, size)
	}

	if err := adapter.Delete(ctx, "world-1.zip"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	items, err = adapter.List(ctx, "")
	if err != nil {
		t.Fatalf("List after delete failed: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("expected 0 items after delete, got %d", len(items))
	}
	if len(seenAuthHeaders) < 5 {
		t.Fatalf("expected SigV4 auth headers on all requests, saw %d", len(seenAuthHeaders))
	}
}
