package skill

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const (
	errRegistry = "installed skill list: %w"
	// errCorrupt is a record that is not what rung writes; %s is its file.
	errCorrupt = "installed skill list %s is not valid, delete it and install again: %w"
	lockSuffix = ".lock"
	// lockPoll is how often a waiting rung tries the lock again.
	lockPoll = 20 * time.Millisecond
)

// LockWait is how long a command that was asked to change the record waits for another rung to finish.
const LockWait = 3 * time.Second

// ErrLocked is why the record was not changed: another rung held its lock for longer than the registry waits.
var ErrLocked = errors.New("another rung holds the lock")

// ErrEdited is why a refresh leaves a stamped copy alone.
var ErrEdited = errors.New("it was edited since it was installed; rung skill install --force replaces it")

// record is one directory the skill was installed into.
type record struct {
	Dir string `json:"dir"`
	// Warned is set once the user has been told why the copy was not refreshed, so that they are told only once.
	Warned bool `json:"warned,omitempty"`
}

// Registry is the file that remembers where the skill was installed, so that a newer rung finds the copies without
// searching the disk.
type Registry struct {
	Path string
	// Wait bounds how long to wait for the lock; zero tries once.
	Wait time.Duration
}

// Add runs install and records dir, which also forgets an earlier warning about it. The record is locked and read
// before install runs, so a record that cannot be used fails with nothing written.
func (r Registry) Add(dir string, install func() error) error {
	return r.update(func(records []record) ([]record, error) {
		if err := install(); err != nil {
			return nil, err
		}
		at := slices.IndexFunc(records, func(c record) bool { return c.Dir == dir })
		if at < 0 {
			return append(records, record{Dir: dir}), nil
		}
		records[at].Warned = false
		return records, nil
	})
}

// update saves what change makes of the records, holding the lock so that no other rung's change is lost. change
// may alter the records it is given.
func (r Registry) update(change func([]record) ([]record, error)) error {
	lock, err := r.lock()
	if err != nil {
		return fmt.Errorf(errRegistry, err)
	}
	// Closing releases the lock.
	defer func() { _ = lock.Close() }()
	records, err := r.load()
	if err != nil {
		return err
	}
	changed, err := change(slices.Clone(records))
	if err != nil || slices.Equal(records, changed) {
		return err
	}
	return r.save(changed)
}

// lock takes the lock file beside the record; the record itself is replaced on every save. The file stays behind,
// and only the lock on it means anything.
func (r Registry) lock() (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(r.Path), dirMode); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(r.Path+lockSuffix, os.O_CREATE|os.O_RDWR, fileMode)
	if err != nil {
		return nil, err
	}
	if err := acquire(f, r.Wait); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return f, nil
}

// acquire locks f, trying until wait has passed. A live holder is never pushed aside, however long it holds on.
func acquire(f *os.File, wait time.Duration) error {
	deadline := time.Now().Add(wait)
	for {
		locked, err := tryLockFile(f)
		switch {
		case err != nil || locked:
			return err
		case !time.Now().Before(deadline):
			return fmt.Errorf("%w: %s", ErrLocked, f.Name())
		}
		time.Sleep(lockPoll)
	}
}

// Empty reports whether nothing was ever installed.
func (r Registry) Empty() (bool, error) {
	records, err := r.load()
	return len(records) == 0, err
}

func (r Registry) load() ([]record, error) {
	data, err := os.ReadFile(r.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf(errRegistry, err)
	}
	var records []record
	if err := json.Unmarshal(data, &records); err != nil {
		return nil, fmt.Errorf(errCorrupt, r.Path, err)
	}
	return records, nil
}

func (r Registry) save(records []record) error {
	data, err := json.Marshal(records)
	if err != nil {
		return fmt.Errorf(errRegistry, err)
	}
	if err := replaceFile(r.Path, data); err != nil {
		return fmt.Errorf(errRegistry, err)
	}
	return nil
}

// Notice is one thing a refresh has to tell the user about a copy.
type Notice struct {
	Path string
	// Err is nil for a rewritten copy, ErrEdited for one left alone, else why it could not be rewritten.
	Err error
}

// Refresh rewrites the recorded copies that another rung wrote with the skill of version. A copy without the stamp is
// skipped, and one that is edited or cannot be rewritten is reported the first time only. The error is about the
// record itself.
func (r Registry) Refresh(version string) ([]Notice, error) {
	// Looked at without the lock first, so that a user who never installed gets no files.
	if empty, err := r.Empty(); empty || err != nil {
		return nil, err
	}
	content := Render(version)
	var notices []Notice
	err := r.update(func(records []record) ([]record, error) {
		for i := range records {
			if n := records[i].refresh(version, content); n != nil {
				notices = append(notices, *n)
			}
		}
		return records, nil
	})
	return notices, err
}

// refresh brings one copy up to content, the skill of version, and returns what there is to say about it.
func (c *record) refresh(version string, content []byte) *Notice {
	path := filepath.Join(c.Dir, FileName)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return c.warnOnce(path, err)
	}
	stamped, ok := stampedVersion(data)
	switch {
	case !ok:
		return nil
	case !Owned(data):
		// An edited copy of this version is not behind.
		if stamped == version {
			return nil
		}
		return c.warnOnce(path, ErrEdited)
	case bytes.Equal(data, content):
		return nil
	}
	// The content differs although rung wrote it: another version, or another build of an unversioned one.
	if err := replaceFile(path, content); err != nil {
		return c.warnOnce(path, err)
	}
	c.Warned = false
	return &Notice{Path: path}
}

// warnOnce reports why a copy was not refreshed, the first time only.
func (c *record) warnOnce(path string, reason error) *Notice {
	if c.Warned {
		return nil
	}
	c.Warned = true
	return &Notice{Path: path, Err: reason}
}
