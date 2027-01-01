package fileutil

import (
	"errors"
	"fmt"
	"os"
	"time"
)

// CorruptError reports a file that could not be decoded. When Quarantined is
// non-empty the original bytes were preserved by renaming the file to that
// path; otherwise the original file was left untouched.
type CorruptError struct {
	Path          string
	Quarantined   string
	Err           error
	QuarantineErr error
}

func (e *CorruptError) Error() string {
	if e.Quarantined != "" {
		return fmt.Sprintf("%s is corrupt: %v (preserved as %s)", e.Path, e.Err, e.Quarantined)
	}
	if e.QuarantineErr != nil {
		return fmt.Sprintf("%s is corrupt: %v; could not quarantine it (%v); the file was left untouched — move or remove it and restart PhoneGlide", e.Path, e.Err, e.QuarantineErr)
	}
	return fmt.Sprintf("%s is corrupt: %v", e.Path, e.Err)
}

func (e *CorruptError) Unwrap() error { return e.Err }

// Recovered reports whether err describes a corrupt file that was successfully
// quarantined, meaning callers may safely write a fresh file at the original
// path without losing data.
func Recovered(err error) bool {
	var ce *CorruptError
	return errors.As(err, &ce) && ce.Quarantined != ""
}

// Quarantine renames path to path+".corrupt-<UTC timestamp>" (adding a numeric
// suffix on collision). It preserves the original bytes for later recovery.
func Quarantine(path string, now time.Time) (string, error) {
	if path == "" {
		return "", errors.New("fileutil: empty path")
	}
	if _, err := os.Stat(path); err != nil {
		return "", err
	}
	base := path + ".corrupt-" + now.UTC().Format("20060102T150405Z")
	dest := base
	for i := 1; i < 10000; i++ {
		_, err := os.Stat(dest)
		if os.IsNotExist(err) {
			break
		}
		if err != nil {
			return "", err
		}
		dest = fmt.Sprintf("%s-%d", base, i)
	}
	if err := renameWithRetry(path, dest); err != nil {
		return "", err
	}
	return dest, nil
}

// QuarantineNow quarantines path using the current time.
func QuarantineNow(path string) (string, error) {
	return Quarantine(path, time.Now())
}

// NewCorruptError quarantines a corrupt file and returns a *CorruptError that
// records both the parse failure and the outcome of preservation.
func NewCorruptError(path string, cause error) *CorruptError {
	qpath, qerr := QuarantineNow(path)
	return &CorruptError{
		Path:          path,
		Quarantined:   qpath,
		Err:           cause,
		QuarantineErr: qerr,
	}
}
