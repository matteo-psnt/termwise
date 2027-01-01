package auth

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"
)

// closingPageWait bounds how long the callback server stays up to finish
// sending the page that tells the user they can close the tab.
const closingPageWait = time.Second

// browserLogin is one trip to the browser: a page to open, and a one-shot
// localhost server for it to come back to.
type browserLogin[T any] struct {
	// Handler receives the callback and puts its outcome on Results.
	Handler http.Handler
	Results <-chan T
	// Page is the address to open, given the port the server is on.
	Page    func(port int) string
	ShowURL func(url string)
	Open    func(url string) error
}

// wait opens the page and returns the callback's outcome.
func (b browserLogin[T]) wait(ctx context.Context) (T, error) {
	var none T
	// Any port is accepted as a callback, so let the OS pick one.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return none, fmt.Errorf("starting the login callback server: %w", err)
	}
	srv := &http.Server{Handler: b.Handler, ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln) //nolint:errcheck // Serve returns ErrServerClosed on shutdown.
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), closingPageWait)
		defer cancel()
		if srv.Shutdown(ctx) != nil {
			srv.Close() //nolint:errcheck,gosec // Shutting down a one-shot server.
		}
	}()

	page := b.Page(ln.Addr().(*net.TCPAddr).Port)
	if b.ShowURL != nil {
		b.ShowURL(page)
	}
	if b.Open != nil {
		_ = b.Open(page) // The printed URL is the fallback.
	}

	select {
	case res := <-b.Results:
		return res, nil
	case <-ctx.Done():
		return none, fmt.Errorf("login timed out or was cancelled: %w", ctx.Err())
	}
}
