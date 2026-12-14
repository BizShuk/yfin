package cache

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// ArchiveStats summarises one archive run.
type ArchiveStats struct {
	Files    int
	BytesIn  int64
	BytesOut int64
}

var (
	dashedDatePattern  = regexp.MustCompile(`(?:^|[._])(\d{4}-\d{2}-\d{2})(?:[._]|$)`)
	compactDatePattern = regexp.MustCompile(`^(\d{8})`)
)

// FileDate returns the date a cache file describes: the `YYYY-MM-DD` part of
// names such as `AAPL.2026-12-11.json`, else a leading `YYYYMMDD` such as
// `20261211_<hash>.json`, else modTime.
func FileDate(name string, modTime time.Time) time.Time {
	if match := dashedDatePattern.FindStringSubmatch(name); match != nil {
		if day, err := time.Parse("2006-01-02", match[1]); err == nil {
			return day
		}
	}
	if match := compactDatePattern.FindStringSubmatch(name); match != nil {
		if day, err := time.Parse("20060102", match[1]); err == nil {
			return day
		}
	}
	return modTime
}

// Archive gzips every `.json` document below relativeDirs (the whole root
// when empty) whose FileDate is before cutoff, replacing `x.json` with
// `x.json.gz`. Each file is written to a temporary file, synced, read back
// and compared before the rename; the plain file is removed last. dryRun only
// counts what would be archived.
func (s *JSONStore) Archive(relativeDirs []string, cutoff time.Time, dryRun bool) (ArchiveStats, error) {
	roots := []string{s.root}
	if len(relativeDirs) > 0 {
		roots = roots[:0]
		for _, dir := range relativeDirs {
			path, err := s.resolve(dir)
			if err != nil {
				return ArchiveStats{}, err
			}
			roots = append(roots, path)
		}
	}
	var stats ArchiveStats
	for _, root := range roots {
		candidates, err := archiveCandidates(root, cutoff)
		if err != nil {
			return stats, err
		}
		for _, candidate := range candidates {
			if dryRun {
				stats.Files++
				stats.BytesIn += candidate.size
				continue
			}
			written, err := archiveFile(candidate.path)
			if err != nil {
				return stats, err
			}
			stats.Files++
			stats.BytesIn += candidate.size
			stats.BytesOut += written
		}
	}
	return stats, nil
}

type archiveCandidate struct {
	path string
	size int64
}

func archiveCandidates(root string, cutoff time.Time) ([]archiveCandidate, error) {
	if _, err := os.Stat(root); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var candidates []archiveCandidate
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || filepath.Ext(entry.Name()) != JSON_EXT || strings.HasPrefix(entry.Name(), ".") {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !FileDate(entry.Name(), info.ModTime()).Before(cutoff) {
			return nil
		}
		candidates = append(candidates, archiveCandidate{path: path, size: info.Size()})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("cache: scan %s: %w", root, err)
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].path < candidates[j].path })
	return candidates, nil
}

// archiveFile replaces path with path.gz and returns the compressed size.
func archiveFile(path string) (int64, error) {
	original, err := os.ReadFile(path)
	if err != nil {
		return 0, fmt.Errorf("cache: archive read %s: %w", path, err)
	}
	temporaryPath := path + GZIP_EXT + ".tmp"
	defer os.Remove(temporaryPath)

	if err := writeGzip(temporaryPath, original); err != nil {
		return 0, fmt.Errorf("cache: archive write %s: %w", path, err)
	}
	if err := verifyGzip(temporaryPath, original); err != nil {
		return 0, fmt.Errorf("cache: archive verify %s: %w", path, err)
	}
	info, err := os.Stat(temporaryPath)
	if err != nil {
		return 0, fmt.Errorf("cache: archive stat %s: %w", path, err)
	}
	if err := os.Rename(temporaryPath, path+GZIP_EXT); err != nil {
		return 0, fmt.Errorf("cache: archive rename %s: %w", path, err)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, fmt.Errorf("cache: archive remove %s: %w", path, err)
	}
	return info.Size(), nil
}

func writeGzip(path string, body []byte) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	writer, err := gzip.NewWriterLevel(file, gzip.BestCompression)
	if err != nil {
		_ = file.Close()
		return err
	}
	if _, err := writer.Write(body); err != nil {
		_ = file.Close()
		return err
	}
	if err := writer.Close(); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

// verifyGzip requires path to decompress back to exactly original, which
// itself must be valid JSON.
func verifyGzip(path string, original []byte) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	body, err := ReadGzip(file)
	if err != nil {
		return err
	}
	if !bytes.Equal(body, original) {
		return errors.New("decompressed content differs from original")
	}
	if !json.Valid(body) {
		return errors.New("original is not valid JSON")
	}
	return nil
}
