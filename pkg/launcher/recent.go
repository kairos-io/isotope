package launcher

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

const maxRecent = 50

// Recent remembers the IDs of the last launched results, newest first, at
// most 50. A nil *Recent is valid and remembers nothing.
type Recent struct {
	path string
	ids  []string
}

// OpenRecent reads $XDG_STATE_HOME/sengu/launcher-recent, one ID per line.
// stateHome is the XDG state directory; when empty, $XDG_STATE_HOME and then
// ~/.local/state are used. A missing or unreadable file gives an empty list.
func OpenRecent(stateHome string) *Recent {
	if stateHome == "" {
		stateHome = os.Getenv("XDG_STATE_HOME")
	}
	if stateHome == "" {
		if home, err := os.UserHomeDir(); err == nil {
			stateHome = filepath.Join(home, ".local", "state")
		}
	}
	r := &Recent{}
	if stateHome == "" {
		return r // no home: save fails cleanly instead of writing a relative path
	}
	r.path = filepath.Join(stateHome, "sengu", "launcher-recent")
	data, err := os.ReadFile(r.path)
	if err != nil {
		return r
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || seen[line] {
			continue
		}
		seen[line] = true
		r.ids = append(r.ids, line)
		if len(r.ids) == maxRecent {
			break
		}
	}
	return r
}

// Rank returns the position of id, 0 being the most recent, or -1.
func (r *Recent) Rank(id string) int {
	if r == nil {
		return -1
	}
	for i, v := range r.ids {
		if v == id {
			return i
		}
	}
	return -1
}

// IDs is a copy of the list, newest first.
func (r *Recent) IDs() []string {
	if r == nil {
		return nil
	}
	return append([]string(nil), r.ids...)
}

// Add moves id to the front and saves the list. The in-memory list is
// updated even when the write fails, so ranking still works this session.
// The file is written to a temp file and renamed over; the directory is
// 0700 and the file 0600.
func (r *Recent) Add(id string) error {
	if r == nil {
		return errors.New("launcher: nil Recent")
	}
	if id == "" || strings.ContainsAny(id, "\r\n") {
		return errors.New("launcher: invalid recent ID")
	}
	ids := make([]string, 0, maxRecent)
	ids = append(ids, id)
	for _, v := range r.ids {
		if v != id && len(ids) < maxRecent {
			ids = append(ids, v)
		}
	}
	r.ids = ids
	return r.save()
}

func (r *Recent) save() error {
	if r.path == "" {
		return errors.New("launcher: no recent file path")
	}
	dir := filepath.Dir(r.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".launcher-recent-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, err = tmp.WriteString(strings.Join(r.ids, "\n") + "\n")
	if err == nil {
		err = tmp.Chmod(0o600)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(name, r.path)
	}
	if err != nil {
		os.Remove(name)
	}
	return err
}
