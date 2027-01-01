package auth

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"
)

// The login has its answer before the browser has its page; the server stays up
// until the page is sent.
func TestBrowserLoginFinishesTheClosingPage(t *testing.T) {
	results := make(chan string, 1)
	pages := make(chan string, 1)
	got, err := browserLogin[string]{
		Results: results,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			results <- "code"
			time.Sleep(50 * time.Millisecond)
			_, _ = fmt.Fprint(w, "you can close this tab")
		}),
		Page: func(port int) string { return fmt.Sprintf("http://127.0.0.1:%d/", port) },
		Open: func(url string) error {
			go func() {
				resp, err := http.Get(url) //nolint:gosec,noctx // The test's own server.
				if err != nil {
					pages <- err.Error()
					return
				}
				defer resp.Body.Close() //nolint:errcheck // Read-only body.
				body, _ := io.ReadAll(resp.Body)
				pages <- string(body)
			}()
			return nil
		},
	}.wait(context.Background())
	if err != nil || got != "code" {
		t.Fatalf("wait = %q, %v", got, err)
	}
	if page := <-pages; page != "you can close this tab" {
		t.Errorf("the browser got %q", page)
	}
}
