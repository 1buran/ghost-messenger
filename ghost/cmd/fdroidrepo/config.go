package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// keystoreConfig is what Gradle and jarsigner need to reach the keys: one
// keystore holding the app key (Gradle signs the APK with it) and the index key
// (the command signs the index jars with it). Both aliases share one file
// because that is the layout the android build already reads.
type keystoreConfig struct {
	storeFile  string
	storePass  string
	keyAlias   string
	keyPass    string
	indexAlias string
}

// publishConfig is the secrets file outside the repository: the repository
// address as the phone sees it, the credentials the phone uses to read and the
// admin token only the publisher knows.
type publishConfig struct {
	path       string
	repoURL    string
	basicUser  string
	basicPass  string
	adminToken string
}

// repoConfig is fdroid/repo.json: the facts about the repository and the app
// that cannot be read from the APK or from the listing files.
type repoConfig struct {
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	License      string   `json:"license"`
	AuthorName   string   `json:"authorName"`
	SourceCode   string   `json:"sourceCode"`
	IssueTracker string   `json:"issueTracker"`
	Categories   []string `json:"categories"`
	Locale       string   `json:"locale"`
	// Added is the RFC3339 timestamp the app was first published at. The index
	// carries it forever, so it lives in the repository instead of being reset
	// on every run.
	Added string `json:"added"`
	// RepoIcon and AppIcon are paths relative to the project root.
	RepoIcon string `json:"repoIcon"`
	AppIcon  string `json:"appIcon"`
}

// projectRoot walks up from the working directory until it finds the Android
// project, so the command runs from the repository root and from ghost/ alike.
func projectRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("failed to get the working directory: %w", err)
	}
	for range 4 {
		marker := filepath.Join(dir, "android", "settings.gradle")
		if info, statErr := os.Stat(marker); statErr == nil && !info.IsDir() {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", errors.New("failed to find the project root: no android/settings.gradle above the working directory")
}

// readProperties reads the KEY=value lines of a properties file. The keystore
// properties and the publish environment file share that format, and so does
// the Gradle one.
func readProperties(path string) (map[string]string, error) {
	raw, err := os.ReadFile(path) //nolint:gosec // the path comes from the flags and from the user's own config
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", path, err)
	}
	values := make(map[string]string)
	for line := range strings.Lines(string(raw)) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, found := strings.Cut(line, "=")
		if !found {
			return nil, fmt.Errorf("failed to parse %s: the line %q is not KEY=value", path, line)
		}
		values[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"'`)
	}
	return values, nil
}

// readKeystore reads android/keystore.properties, which is gitignored, so the
// keys stay outside the repository.
func readKeystore(root string) (*keystoreConfig, error) {
	path := filepath.Join(root, "android", "keystore.properties")
	values, err := readProperties(path)
	if err != nil {
		return nil, err
	}
	ks := &keystoreConfig{
		storeFile:  values["storeFile"],
		storePass:  values["storePassword"],
		keyAlias:   values["keyAlias"],
		keyPass:    values["keyPassword"],
		indexAlias: values["indexKeyAlias"],
	}
	if ks.indexAlias == "" {
		ks.indexAlias = defaultIndexAlias
	}
	if ks.storeFile == "" || ks.storePass == "" || ks.keyAlias == "" {
		return nil, fmt.Errorf("failed to read %s: storeFile, storePassword and keyAlias are required", path)
	}
	if ks.keyPass == "" {
		ks.keyPass = ks.storePass
	}
	return ks, nil
}

// readPublish reads the publish secrets file. The repository address is needed
// by every run, because the index carries it; the credentials are only needed
// to upload and to serve the repository locally.
func readPublish(path string) (*publishConfig, error) {
	values, err := readProperties(path)
	if err != nil {
		return nil, err
	}
	cfg := &publishConfig{
		path:       path,
		repoURL:    strings.TrimSuffix(values["REPO_URL"], "/"),
		basicUser:  values["BASIC_USER"],
		basicPass:  values["BASIC_PASS"],
		adminToken: values["ADMIN_TOKEN"],
	}
	if cfg.repoURL == "" {
		return nil, fmt.Errorf("failed to read %s: REPO_URL is required", path)
	}
	if !strings.HasPrefix(cfg.repoURL, "http://") && !strings.HasPrefix(cfg.repoURL, "https://") {
		return nil, fmt.Errorf("failed to read %s: REPO_URL %q is not an http address", path, cfg.repoURL)
	}
	return cfg, nil
}

// validate checks the credentials the upload and the local server need.
func (c *publishConfig) validate() error {
	if c.basicUser == "" || c.basicPass == "" || c.adminToken == "" {
		return fmt.Errorf("failed to read %s: BASIC_USER, BASIC_PASS and ADMIN_TOKEN are required", c.path)
	}
	return nil
}

// readRepoConfig reads fdroid/repo.json, the repository's own description.
func readRepoConfig(root string) (*repoConfig, error) {
	path := filepath.Join(root, "fdroid", "repo.json")
	raw, err := os.ReadFile(path) //nolint:gosec // the path is derived from the located project root
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", path, err)
	}
	var cfg repoConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", path, err)
	}
	if cfg.Name == "" || cfg.License == "" || cfg.Locale == "" {
		return nil, fmt.Errorf("failed to read %s: name, license and locale are required", path)
	}
	if _, err := cfg.addedAt(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// addedAt returns the first publish timestamp in milliseconds, the unit the
// index uses.
func (c *repoConfig) addedAt() (int64, error) {
	ts, err := parseTimestamp(c.Added)
	if err != nil {
		return 0, fmt.Errorf("failed to parse the added timestamp %q: %w", c.Added, err)
	}
	return ts, nil
}
