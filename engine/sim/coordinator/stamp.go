package coordinator

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// stamp.go — how a restored backup is noticed.
//
// Each change of the database writes a new random stamp, into the database and into a
// file beside it. A database from a backup has an older stamp than the file. A key that
// was revoked since then would be valid again, so all keys are made invalid (store.go).
//
// The file is written before the commit. If the program dies between the two, the stamps
// differ too, and all keys are lost for nothing. The other order could miss a revocation.
//
// It is random and not a counter, because a counter that starts again after a lost file
// reaches an old value a second time.

const stampFileName = "stamp"

// stampError is a failure to read or write the file. The service then stops serving,
// because it cannot know if its keys are still good.
type stampError struct{ err error }

func (e *stampError) Error() string { return "the stamp file: " + e.err.Error() }
func (e *stampError) Unwrap() error { return e.err }

// checkStateDir makes sure that a missing file means a missing file. Without this, a
// wrong setting would make all keys invalid.
func checkStateDir(dir string) error {
	if dir == "" {
		return errors.New("STATE_DIRECTORY is not set")
	}
	info, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("STATE_DIRECTORY: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("STATE_DIRECTORY: %s is not a directory", dir)
	}
	return nil
}

// readStamp returns "" when there is no file.
func readStamp(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, stampFileName))
	if errors.Is(err, fs.ErrNotExist) {
		// The directory itself must still be there.
		if err := checkStateDir(dir); err != nil {
			return "", &stampError{err}
		}
		return "", nil
	}
	if err != nil {
		return "", &stampError{err}
	}
	return strings.TrimSpace(string(data)), nil
}

// writeStamp replaces the file in one step, and returns when it is on the disk.
func writeStamp(dir, stamp string) error {
	if err := replaceStamp(dir, stamp); err != nil {
		return &stampError{err}
	}
	return nil
}

func replaceStamp(dir, stamp string) error {
	f, err := os.CreateTemp(dir, stampFileName+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // does nothing after the rename
	_, err = f.WriteString(stamp + "\n")
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(f.Name(), filepath.Join(dir, stampFileName)); err != nil {
		return err
	}
	if runtime.GOOS == "windows" { // it cannot sync a directory; only tests run there
		return nil
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
