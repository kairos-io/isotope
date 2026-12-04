package launcher

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRecentMissingFile(t *testing.T) {
	r := OpenRecent(t.TempDir())
	if r.Rank("x") != -1 || len(r.ids) != 0 {
		t.Fatal("missing file must give an empty list")
	}
}

func TestRecentCapAndOrder(t *testing.T) {
	home := t.TempDir()
	r := OpenRecent(home)
	for i := 0; i < 51; i++ {
		if err := r.Add(fmt.Sprintf("app:%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if len(r.ids) != 50 || r.Rank("app:50") != 0 || r.Rank("app:0") != -1 || r.Rank("app:1") != 49 {
		t.Fatalf("cap/order wrong: %d ids, first %q", len(r.ids), r.ids[0])
	}
	if err := r.Add("app:1"); err != nil {
		t.Fatal(err)
	}
	if r.Rank("app:1") != 0 || len(r.ids) != 50 {
		t.Fatal("re-add must move to front")
	}
	path := filepath.Join(home, "sengu", "launcher-recent")
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("file: %v %v", fi, err)
	}
	if fi, _ := os.Stat(filepath.Dir(path)); fi.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode %v", fi.Mode().Perm())
	}
	if ents, _ := os.ReadDir(filepath.Dir(path)); len(ents) != 1 {
		t.Fatalf("temp file left behind: %v", ents)
	}
	r2 := OpenRecent(home)
	if r2.Rank("app:1") != 0 || r2.Rank("app:50") != 1 || len(r2.ids) != 50 {
		t.Fatal("reload mismatch")
	}
}

func TestRecentRejectsBadIDs(t *testing.T) {
	r := OpenRecent(t.TempDir())
	for _, id := range []string{"", "a\nb", "a\rb"} {
		if r.Add(id) == nil {
			t.Fatalf("Add(%q) must fail", id)
		}
	}
}

func TestRecentNilAndWriteFailure(t *testing.T) {
	var nilr *Recent
	if nilr.Rank("x") != -1 || nilr.Add("x") == nil {
		t.Fatal("nil Recent must not panic and Add must error")
	}
	if Search("a", []Result{{ID: "a", Title: "a"}}, nil) == nil {
		t.Fatal("nil recents must work")
	}
	// State home is a file, so MkdirAll fails.
	f := filepath.Join(t.TempDir(), "file")
	os.WriteFile(f, nil, 0o600)
	r := OpenRecent(f)
	if r.Add("x") == nil {
		t.Fatal("write failure must be reported")
	}
	if r.Rank("x") != 0 {
		t.Fatal("in-memory list should still update")
	}
}

func TestRecentIDsNewestFirst(t *testing.T) {
	t.Parallel()
	r := OpenRecent(t.TempDir())
	_ = r.Add("a")
	_ = r.Add("b")
	_ = r.Add("a")
	if got := r.IDs(); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("IDs = %v", got)
	}
	got := r.IDs()
	got[0] = "x"
	if r.IDs()[0] != "a" {
		t.Fatal("IDs returned the internal slice")
	}
	if (*Recent)(nil).IDs() != nil {
		t.Fatal("nil Recent has IDs")
	}
}
