// Package cosmicconfig reads and writes cosmic-config files, the one-key-
// per-file store COSMIC apps keep under ~/.config/cosmic, and parses the RON
// scalars in them. It is pure Go, so the isotope CLI can use it too.
package cosmicconfig

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Context names one cosmic-config: the app's id, the schema version
// directory, the user's home and the system directories searched when the
// user has no file of their own.
type Context struct {
	Name       string   // e.g. "com.system76.CosmicTk"
	Version    string   // the version directory, e.g. "v1"
	Home       string   // the user's home directory
	SystemDirs []string // searched in order, each laid out as <dir>/<Name>/<Version>/<key>
}

func (c Context) userDir() string {
	return filepath.Join(c.Home, ".config", "cosmic", c.Name, c.Version)
}

// Read returns the raw text of key. The user's file wins, then the first
// system directory that has the key. fromUser tells which one answered.
// The error is fs.ErrNotExist when no file has the key.
func (c Context) Read(key string) (raw string, fromUser bool, err error) {
	b, err := os.ReadFile(filepath.Join(c.userDir(), key))
	if err == nil {
		return string(b), true, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", false, err
	}
	for _, d := range c.SystemDirs {
		b, err := os.ReadFile(filepath.Join(d, c.Name, c.Version, key))
		if err == nil {
			return string(b), false, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", false, err
		}
	}
	return "", false, fs.ErrNotExist
}

// Write stores raw as the user's value of key. It writes a temp file in the
// same directory and renames it, so a reader never sees half a value.
func (c Context) Write(key, raw string) error {
	dir := c.userDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+key+".tmp*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.WriteString(raw)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp, 0o644)
	}
	if err == nil {
		err = os.Rename(tmp, filepath.Join(dir, key))
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// Remove deletes the user's value of key, so the system's shows again. A key
// the user never set is not an error.
func (c Context) Remove(key string) error {
	err := os.Remove(filepath.Join(c.userDir(), key))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Ident returns raw as a RON identifier, such as Never or Dark. ok is false
// for anything else: a tuple, a string, a number.
func Ident(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	for i, r := range s {
		switch {
		case r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z':
		case i > 0 && r >= '0' && r <= '9':
		default:
			return "", false
		}
	}
	return s, true
}

// Bool returns raw as a RON bool.
func Bool(raw string) (v, ok bool) {
	switch strings.TrimSpace(raw) {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	return false, false
}

// Float returns raw as a RON number.
func Float(raw string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	return f, err == nil
}
