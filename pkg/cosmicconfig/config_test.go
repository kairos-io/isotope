package cosmicconfig

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func put(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func ctx(t *testing.T) Context {
	root := t.TempDir()
	return Context{
		Name:       "com.system76.CosmicTk",
		Version:    "v1",
		Home:       filepath.Join(root, "home"),
		SystemDirs: []string{filepath.Join(root, "etc"), filepath.Join(root, "usr")},
	}
}

func TestReadPrefersUserFile(t *testing.T) {
	c := ctx(t)
	put(t, filepath.Join(c.Home, ".config/cosmic/com.system76.CosmicTk/v1/k"), "User")
	put(t, filepath.Join(c.SystemDirs[0], "com.system76.CosmicTk/v1/k"), "System")
	raw, fromUser, err := c.Read("k")
	if err != nil || raw != "User" || !fromUser {
		t.Fatalf("Read = %q, %v, %v", raw, fromUser, err)
	}
}

func TestReadFallsBackToSystem(t *testing.T) {
	c := ctx(t)
	put(t, filepath.Join(c.SystemDirs[1], "com.system76.CosmicTk/v1/k"), "Second")
	raw, fromUser, err := c.Read("k")
	if err != nil || raw != "Second" || fromUser {
		t.Fatalf("Read = %q, %v, %v", raw, fromUser, err)
	}
	put(t, filepath.Join(c.SystemDirs[0], "com.system76.CosmicTk/v1/k"), "First")
	if raw, _, _ := c.Read("k"); raw != "First" {
		t.Errorf("Read = %q, want the first system dir", raw)
	}
	if _, _, err := c.Read("missing"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing key: %v, want fs.ErrNotExist", err)
	}
}

func TestWriteIsAtomicAndCreatesDirs(t *testing.T) {
	c := ctx(t)
	if err := c.Write("k", "Dark"); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(c.Home, ".config/cosmic/com.system76.CosmicTk/v1")
	fi, err := os.Stat(filepath.Join(dir, "k"))
	if err != nil || fi.Mode().Perm() != 0o644 {
		t.Fatalf("stat: %v, %v", fi, err)
	}
	if err := c.Write("k", "Light"); err != nil {
		t.Fatal(err)
	}
	ents, _ := os.ReadDir(dir)
	if len(ents) != 1 {
		t.Errorf("%d files left in %s, want only k (no temp file)", len(ents), dir)
	}
	if raw, fromUser, _ := c.Read("k"); raw != "Light" || !fromUser {
		t.Errorf("Read = %q, %v", raw, fromUser)
	}
	if err := c.Remove("k"); err != nil {
		t.Fatal(err)
	}
	if err := c.Remove("k"); err != nil {
		t.Errorf("removing a missing key: %v", err)
	}
	if _, _, err := c.Read("k"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("after Remove: %v", err)
	}
}

func TestScalars(t *testing.T) {
	if s, ok := Ident("Never\n"); !ok || s != "Never" {
		t.Errorf("Ident = %q, %v", s, ok)
	}
	if _, ok := Ident("(1,2)"); ok {
		t.Error("Ident accepted a tuple")
	}
	if b, ok := Bool(" true "); !ok || !b {
		t.Errorf("Bool = %v, %v", b, ok)
	}
	if b, ok := Bool("false"); !ok || b {
		t.Errorf("Bool false = %v, %v", b, ok)
	}
	if _, ok := Bool("yes"); ok {
		t.Error("Bool accepted yes")
	}
	if f, ok := Float("0.5"); !ok || f != 0.5 {
		t.Errorf("Float = %v, %v", f, ok)
	}
	if _, ok := Float("x"); ok {
		t.Error("Float accepted x")
	}
}
