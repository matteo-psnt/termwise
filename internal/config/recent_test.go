package config

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestAddRecentModelMovesToFrontAndCaps(t *testing.T) {
	path := filepath.Join(t.TempDir(), "recent-models.json")
	if got := LoadRecentModels(path); got != nil {
		t.Fatalf("missing file = %v, want nil", got)
	}
	for _, k := range []string{"a/1", "a/2", "b/1", "a/1", "c/1", "c/2", "c/3"} {
		if err := AddRecentModel(path, k); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"c/3", "c/2", "c/1", "a/1", "b/1"}
	if got := LoadRecentModels(path); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
