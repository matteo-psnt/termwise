package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
)

// recentLimit is how many recently used models are kept.
const recentLimit = 5

// RecentModelsPath is the file next to the config that lists recently used
// models. termwise writes it; it is not meant to be edited.
func RecentModelsPath(cfgPath string) string {
	return filepath.Join(filepath.Dir(cfgPath), "recent-models.json")
}

// LoadRecentModels returns the recently used models as "provider/model",
// newest first. A missing or unreadable file means none.
func LoadRecentModels(path string) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var keys []string
	if json.Unmarshal(data, &keys) != nil {
		return nil
	}
	return keys
}

// AddRecentModel moves key ("provider/model") to the front of the list,
// keeping at most recentLimit.
func AddRecentModel(path, key string) error {
	keys := slices.DeleteFunc(LoadRecentModels(path), func(k string) bool { return k == key })
	keys = append([]string{key}, keys...)
	keys = keys[:min(len(keys), recentLimit)]
	data, err := json.Marshal(keys)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
