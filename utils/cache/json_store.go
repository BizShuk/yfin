// Package cache owns reusable yfin cache mechanics.
package cache

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// JSON_EXT is the extension of a hot cache document; GZIP_EXT is appended to
// it when the document is archived (`<name>.json.gz`).
const (
	JSON_EXT = ".json"
	GZIP_EXT = ".gz"
)

// JSONStore persists JSON documents below one fixed root. Callers address a
// document by its logical `.json` path; an archived `.json.gz` twin is read
// and listed under that same path.
type JSONStore struct {
	root string
}

// NewJSONStore creates a store rooted at root.
func NewJSONStore(root string) (*JSONStore, error) {
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("cache: root is required")
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("cache: resolve root: %w", err)
	}
	if err := os.MkdirAll(absolute, 0o755); err != nil {
		return nil, fmt.Errorf("cache: create root %s: %w", absolute, err)
	}
	return &JSONStore{root: absolute}, nil
}

// Root returns the absolute cache root.
func (s *JSONStore) Root() string {
	return s.root
}

// Read decodes one JSON document, falling back to its archived `.gz` twin
// when the plain file does not exist.
func (s *JSONStore) Read(relativePath string, destination any) error {
	path, err := s.resolve(relativePath)
	if err != nil {
		return err
	}
	body, err := readDocument(path)
	if err != nil {
		return fmt.Errorf("cache: read %s: %w", relativePath, err)
	}
	if err := json.Unmarshal(body, destination); err != nil {
		return fmt.Errorf("cache: decode %s: %w", relativePath, err)
	}
	return nil
}

// Write atomically replaces one JSON document.
func (s *JSONStore) Write(relativePath string, value any) error {
	path, err := s.resolve(relativePath)
	if err != nil {
		return err
	}
	body, err := encodeLayout(value)
	if err != nil {
		return fmt.Errorf("cache: encode %s: %w", relativePath, err)
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("cache: create directory %s: %w", dir, err)
	}
	file, err := os.CreateTemp(dir, ".yfin-*.tmp")
	if err != nil {
		return fmt.Errorf("cache: create temporary file in %s: %w", dir, err)
	}
	temporaryPath := file.Name()
	defer os.Remove(temporaryPath)

	if err := file.Chmod(0o644); err != nil {
		_ = file.Close()
		return fmt.Errorf("cache: set temporary permissions: %w", err)
	}
	if _, err := file.Write(body); err != nil {
		_ = file.Close()
		return fmt.Errorf("cache: write temporary file: %w", err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return fmt.Errorf("cache: sync temporary file: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("cache: close temporary file: %w", err)
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return fmt.Errorf("cache: replace %s: %w", relativePath, err)
	}
	if err := os.Remove(path + GZIP_EXT); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("cache: remove archived %s: %w", relativePath, err)
	}
	return nil
}

// List returns direct JSON children of relativeDir as root-relative logical
// `.json` paths; an archived `.json.gz` appears once under its `.json` name.
func (s *JSONStore) List(relativeDir string) ([]string, error) {
	dir, err := s.resolve(relativeDir)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("cache: list %s: %w", relativeDir, err)
	}
	seen := make(map[string]struct{}, len(entries))
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name, ok := LogicalName(entry.Name())
		if !ok {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		paths = append(paths, filepath.Join(filepath.Clean(relativeDir), name))
	}
	sort.Strings(paths)
	return paths, nil
}

// LogicalName maps a cache file name (`x.json` or `x.json.gz`) to its logical
// `.json` name; ok is false for any other file.
func LogicalName(name string) (string, bool) {
	name = strings.TrimSuffix(name, GZIP_EXT)
	if filepath.Ext(name) != JSON_EXT {
		return "", false
	}
	return name, true
}

// readDocument returns path's bytes, or the decompressed bytes of path.gz
// when path does not exist; a missing pair keeps fs.ErrNotExist.
func readDocument(path string) ([]byte, error) {
	body, err := os.ReadFile(path)
	if err == nil || !errors.Is(err, fs.ErrNotExist) {
		return body, err
	}
	archived, gzErr := os.Open(path + GZIP_EXT)
	if errors.Is(gzErr, fs.ErrNotExist) {
		return nil, err
	}
	if gzErr != nil {
		return nil, gzErr
	}
	defer archived.Close()
	return ReadGzip(archived)
}

// ReadGzip returns the decompressed content of one gzip stream.
func ReadGzip(r io.Reader) ([]byte, error) {
	reader, err := gzip.NewReader(r)
	if err != nil {
		return nil, fmt.Errorf("open gzip: %w", err)
	}
	defer reader.Close()
	body, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("decompress gzip: %w", err)
	}
	return body, nil
}

func (s *JSONStore) resolve(relativePath string) (string, error) {
	if strings.TrimSpace(relativePath) == "" || filepath.IsAbs(relativePath) {
		return "", fmt.Errorf("cache: path must be a non-empty relative path: %q", relativePath)
	}
	clean := filepath.Clean(relativePath)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("cache: path escapes root: %q", relativePath)
	}
	path := filepath.Join(s.root, clean)
	relativeToRoot, err := filepath.Rel(s.root, path)
	if err != nil || relativeToRoot == ".." || strings.HasPrefix(relativeToRoot, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("cache: path escapes root: %q", relativePath)
	}
	return path, nil
}
