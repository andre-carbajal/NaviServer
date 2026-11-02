package loader

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRequestGetCancellation(t *testing.T) {
	started := make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("User-Agent"); got != loaderUserAgent {
			t.Errorf("User-Agent mismatch: got %q want %q", got, loaderUserAgent)
		}
		close(started)
		<-r.Context().Done()
	}))
	defer s.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, err := requestGet(ctx, s.URL); done <- err }()
	<-started
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("provider request did not cancel")
	}
}
func TestContextBoundFactories(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, name := range GetAvailableLoaders() {
		l, err := GetLoaderContext(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = l.GetSupportedVersions(LoaderOptions{MCVersion: "1.21"}); err == nil {
			t.Fatalf("%s ignores cancellation", name)
		}
	}
}
