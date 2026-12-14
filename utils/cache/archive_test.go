package cache

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestFileDate(t *testing.T) {
	mtime := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	cases := map[string]time.Time{
		"20240102_abc.json":                           time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC),
		"AAPL.2023-05-06.json":                        time.Date(2023, 5, 6, 0, 0, 0, 0, time.UTC),
		"2022-07-08.json":                             time.Date(2022, 7, 8, 0, 0, 0, 0, time.UTC),
		"20250101T000000Z_20250108T000000Z_true.json": time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
		"sii_2024Q1.json":                             mtime,
	}
	for name, want := range cases {
		require.Equal(t, want, FileDate(name, mtime), name)
	}
}

func TestArchiveGzipsOnlyOldFilesAndStaysReadable(t *testing.T) {
	store, err := NewJSONStore(t.TempDir())
	require.NoError(t, err)
	require.NoError(t, store.Write("twse/T86/20240102_a.json", map[string]any{"data": []any{[]any{"2330", 1}}}))
	require.NoError(t, store.Write("twse/T86/20261211_b.json", map[string]int{"n": 2}))
	require.NoError(t, store.Write("news/AAPL.2020-01-01.json", map[string]int{"n": 3}))
	cutoff := time.Date(2025, 12, 14, 0, 0, 0, 0, time.UTC)

	dry, err := store.Archive([]string{"twse"}, cutoff, true)
	require.NoError(t, err)
	require.Equal(t, 1, dry.Files)
	_, err = os.Stat(filepath.Join(store.Root(), "twse/T86/20240102_a.json"))
	require.NoError(t, err, "dry run leaves files untouched")

	stats, err := store.Archive([]string{"twse"}, cutoff, false)
	require.NoError(t, err)
	require.Equal(t, 1, stats.Files)
	require.Positive(t, stats.BytesOut)

	_, err = os.Stat(filepath.Join(store.Root(), "twse/T86/20240102_a.json"))
	require.True(t, errors.Is(err, fs.ErrNotExist))
	_, err = os.Stat(filepath.Join(store.Root(), "twse/T86/20240102_a.json.gz"))
	require.NoError(t, err)
	_, err = os.Stat(filepath.Join(store.Root(), "news/AAPL.2020-01-01.json"))
	require.NoError(t, err, "directories outside --dir are untouched")

	var got map[string]any
	require.NoError(t, store.Read("twse/T86/20240102_a.json", &got))
	require.Equal(t, map[string]any{"data": []any{[]any{"2330", float64(1)}}}, got)

	paths, err := store.List("twse/T86")
	require.NoError(t, err)
	require.Equal(t, []string{"twse/T86/20240102_a.json", "twse/T86/20261211_b.json"}, paths)

	again, err := store.Archive([]string{"twse"}, cutoff, false)
	require.NoError(t, err)
	require.Zero(t, again.Files, "archived files are not archived twice")
}

func TestArchiveRejectsInvalidJSONAndKeepsOriginal(t *testing.T) {
	store, err := NewJSONStore(t.TempDir())
	require.NoError(t, err)
	path := filepath.Join(store.Root(), "twse", "T86", "20200101_bad.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("{broken"), 0o644))

	_, err = store.Archive(nil, time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), false)
	require.Error(t, err)
	_, err = os.Stat(path)
	require.NoError(t, err)
	_, err = os.Stat(path + GZIP_EXT)
	require.True(t, errors.Is(err, fs.ErrNotExist))
	_, err = os.Stat(path + GZIP_EXT + ".tmp")
	require.True(t, errors.Is(err, fs.ErrNotExist))
}
