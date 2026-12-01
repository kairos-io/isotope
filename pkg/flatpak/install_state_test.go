package flatpak

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestInstallStateLifecycle(t *testing.T) {
	dir := t.TempDir()
	if _, ok := ReadInstall(dir); ok {
		t.Fatal("a batch before any started")
	}
	l, err := BeginInstall(dir, []string{"org.mozilla.firefox", "org.videolan.VLC"})
	if err != nil {
		t.Fatal(err)
	}
	st, ok := ReadInstall(dir)
	want := InstallState{IDs: []string{"org.mozilla.firefox", "org.videolan.VLC"}, Total: 2, PID: os.Getpid()}
	if !ok || !reflect.DeepEqual(st, want) {
		t.Fatalf("first state %+v %v", st, ok)
	}
	if fi, err := os.Stat(InstallStatePath(dir)); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("state file %v %v", fi, err)
	}
	if _, err := BeginInstall(dir, []string{"x"}); !errors.Is(err, ErrInstallBusy) {
		t.Errorf("a second batch: %v", err)
	}
	if err := l.Update(1, "org.videolan.VLC"); err != nil {
		t.Fatal(err)
	}
	if st, ok = ReadInstall(dir); !ok || st.Done != 1 || st.Current != "org.videolan.VLC" {
		t.Errorf("after one app %+v %v", st, ok)
	}
	l.End()
	if _, ok := ReadInstall(dir); ok {
		t.Error("a batch after End")
	}
	if _, err := os.Stat(InstallStatePath(dir)); !os.IsNotExist(err) {
		t.Errorf("state file left: %v", err)
	}
	l.End() // twice is harmless
	if err := l.Update(2, ""); err != nil {
		t.Errorf("Update after End: %v", err)
	}
}

func TestInstallStateLeftByAKilledBatch(t *testing.T) {
	dir := t.TempDir()
	path := InstallStatePath(dir)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"ids":["a"],"total":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := ReadInstall(dir); ok {
		t.Error("a file nobody holds is a batch")
	}
	l, err := BeginInstall(dir, []string{"b"})
	if err != nil {
		t.Fatalf("a new batch over a stale file: %v", err)
	}
	st, ok := ReadInstall(dir)
	if !ok || !reflect.DeepEqual(st.IDs, []string{"b"}) {
		t.Errorf("state %+v %v", st, ok)
	}
	l.End()
}

func TestInstallStateWithoutRuntimeDir(t *testing.T) {
	if InstallStatePath("") != "" {
		t.Error("a path without a runtime dir")
	}
	if _, err := BeginInstall("", []string{"a"}); err == nil {
		t.Error("began without a runtime dir")
	}
	if _, ok := ReadInstall(""); ok {
		t.Error("a batch without a runtime dir")
	}
}
