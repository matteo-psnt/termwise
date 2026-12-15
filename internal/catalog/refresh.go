package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"charm.land/catwalk/v3/pkg/catwalk"
)

// catwalkURL is Charm's hosted catalog, the same one Crush reads.
const catwalkURL = "https://catwalk.charm.land"

// staleAfter is how old the cache may get before a background refresh is
// worth starting. Model metadata changes on the scale of weeks.
const staleAfter = 24 * time.Hour

// refreshTimeout bounds one fetch so a slow network never holds anything up.
const refreshTimeout = 10 * time.Second

// cacheFile is what Refresh writes: the full provider list plus the ETag that
// lets the next fetch come back as 304 Not Modified.
type cacheFile struct {
	ETag      string             `json:"etag"`
	FetchedAt time.Time          `json:"fetched_at"`
	Providers []catwalk.Provider `json:"providers"`
}

// cachePath is a variable so tests can point it at a temp dir.
var cachePath = func() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "termwise", "catalog.json"), nil
}

// readCache returns the cached providers, or false when there is no usable
// cache. A corrupt or empty file counts as no cache: the embedded snapshot is
// always a valid fallback, so there is nothing for the user to fix.
func readCache() ([]catwalk.Provider, bool) {
	cf, ok := loadCacheFile()
	if !ok || len(cf.Providers) == 0 {
		return nil, false
	}
	return cf.Providers, true
}

func loadCacheFile() (cacheFile, bool) {
	path, err := cachePath()
	if err != nil {
		return cacheFile{}, false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return cacheFile{}, false
	}
	var cf cacheFile
	if err := json.Unmarshal(raw, &cf); err != nil {
		return cacheFile{}, false
	}
	return cf, true
}

// RefreshInBackground starts a refresh when the cache is missing or older
// than staleAfter, and returns immediately. A short-lived process may exit
// before the fetch finishes; the cache is written atomically, so that only
// means the refresh happens on a later run.
//
// Staleness is judged from the file's mtime rather than by parsing it: this
// runs on every startup, including the shell keybinding, and every write
// (including a 304's timestamp bump) goes through writeCache, so the mtime is
// the fetch time.
func RefreshInBackground() {
	if path, err := cachePath(); err == nil {
		if fi, err := os.Stat(path); err == nil && time.Since(fi.ModTime()) < staleAfter {
			return
		}
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), refreshTimeout)
		defer cancel()
		// Best-effort: the current data stays in use on failure.
		_ = Refresh(ctx)
	}()
}

// Refresh fetches the catalog from catwalk, writes the cache, and switches
// this process over to the new data. On 304 Not Modified it only bumps the
// cache timestamp.
func Refresh(ctx context.Context) error {
	return refresh(ctx, catwalkURL)
}

// refresh does its own GET rather than using catwalk.Client: the client
// discards the response's ETag, and an ETag recomputed from re-marshalled
// providers does not match the server's, so every check would download the
// full ~700 KB catalog instead of getting a 304.
func refresh(ctx context.Context, baseURL string) error {
	prev, _ := loadCacheFile()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/v3/providers", nil)
	if err != nil {
		return err
	}
	if prev.ETag != "" && len(prev.Providers) > 0 {
		req.Header.Set("If-None-Match", prev.ETag)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close() //nolint:errcheck // Read-only body.

	switch resp.StatusCode {
	case http.StatusNotModified:
		prev.FetchedAt = time.Now()
		return writeCache(prev)
	case http.StatusOK:
	default:
		return fmt.Errorf("catwalk: unexpected status %d", resp.StatusCode)
	}

	var providers []catwalk.Provider
	if err := json.NewDecoder(resp.Body).Decode(&providers); err != nil {
		return fmt.Errorf("catwalk: decode providers: %w", err)
	}
	if len(providers) == 0 {
		return errors.New("catwalk returned no providers")
	}
	cf := cacheFile{ETag: resp.Header.Get("ETag"), FetchedAt: time.Now(), Providers: providers}
	if err := writeCache(cf); err != nil {
		return err
	}
	replace(providers)
	return nil
}

// writeCache writes via a temp file and rename, so a process killed mid-write
// never leaves a truncated cache behind.
func writeCache(cf cacheFile) error {
	path, err := cachePath()
	if err != nil {
		return err
	}
	raw, err := json.Marshal(cf)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".catalog-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // No-op after a successful rename.
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close() //nolint:errcheck,gosec // Already failing; the write error is the one to report.
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
