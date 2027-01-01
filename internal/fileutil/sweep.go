package fileutil

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// StaleTempAge is the age after which abandoned temp files are swept.
const StaleTempAge = 24 * time.Hour

// SweepStaleTemps removes temporary files in dir (hidden ".*.tmp" files)
// whose modification time is older than maxAge. It is safe to call at
// startup; errors listing the directory are returned, while individual
// removal failures (for example a temp file still open on Windows) are
// ignored so a busy file never blocks startup.
func SweepStaleTemps(dir string, maxAge time.Duration) ([]string, error) {
	if dir == "" {
		return nil, nil
	}
	if maxAge <= 0 {
		maxAge = StaleTempAge
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	cutoff := time.Now().Add(-maxAge)
	var removed []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".tmp") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if !info.ModTime().Before(cutoff) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, name)); err == nil {
			removed = append(removed, name)
		}
	}
	return removed, nil
}
