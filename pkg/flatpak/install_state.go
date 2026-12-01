package flatpak

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// Sengu Welcome installs the apps picked on its Apps page in the
// background, and keeps installing them after its window has closed. While
// a batch runs it holds an exclusive flock on InstallStatePath and keeps
// the batch's progress in that file, so Sengu System's Apps page can say
// "Installing your apps" instead of reading a Flatpak installation that is
// still being made. The file goes when the batch ends.

// InstallStateName is the state file's name under $XDG_RUNTIME_DIR/sengu.
const InstallStateName = "apps-installing.json"

// ErrInstallBusy: another batch holds the state file.
var ErrInstallBusy = errors.New("another app install is running")

// InstallState is a running batch: the app IDs, how many are done, the
// one being installed, and the process that installs them.
type InstallState struct {
	IDs     []string `json:"ids"`
	Done    int      `json:"done"`
	Total   int      `json:"total"`
	Current string   `json:"current,omitempty"`
	PID     int      `json:"pid"`
}

// InstallStatePath is the state file in runtimeDir (the XDG_RUNTIME_DIR),
// "" without one.
func InstallStatePath(runtimeDir string) string {
	if runtimeDir == "" {
		return ""
	}
	return filepath.Join(runtimeDir, "sengu", InstallStateName)
}

// InstallLock is a batch's hold on the state file.
type InstallLock struct {
	f  *os.File
	st InstallState
}

// BeginInstall takes the state file in runtimeDir for a batch of ids and
// writes its first state. ErrInstallBusy when another batch holds it.
func BeginInstall(runtimeDir string, ids []string) (*InstallLock, error) {
	path := InstallStatePath(runtimeDir)
	if path == "" {
		return nil, errors.New("no XDG_RUNTIME_DIR")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrInstallBusy
		}
		return nil, err
	}
	l := &InstallLock{f: f, st: InstallState{IDs: append([]string(nil), ids...), Total: len(ids), PID: os.Getpid()}}
	if err := l.write(); err != nil {
		l.End()
		return nil, err
	}
	return l, nil
}

// Update records that done apps are finished and current is being
// installed ("" between apps).
func (l *InstallLock) Update(done int, current string) error {
	if l == nil || l.f == nil {
		return nil
	}
	l.st.Done, l.st.Current = done, current
	return l.write()
}

func (l *InstallLock) write() error {
	b, err := json.Marshal(l.st)
	if err != nil {
		return err
	}
	if err := l.f.Truncate(0); err != nil {
		return err
	}
	_, err = l.f.WriteAt(b, 0)
	return err
}

// End removes the state file and lets the lock go.
func (l *InstallLock) End() {
	if l == nil || l.f == nil {
		return
	}
	os.Remove(l.f.Name())
	l.f.Close()
	l.f = nil
}

// ReadInstall reports a batch that holds the state file in runtimeDir,
// with its state. A file nobody holds (left by a batch that was killed)
// is not a batch. A state that cannot be read while the lock is held
// (being written) is a batch with an empty state.
func ReadInstall(runtimeDir string) (InstallState, bool) {
	path := InstallStatePath(runtimeDir)
	if path == "" {
		return InstallState{}, false
	}
	f, err := os.Open(path)
	if err != nil {
		return InstallState{}, false
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err == nil {
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		return InstallState{}, false
	}
	var st InstallState
	if b, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(b, &st) != nil {
			st = InstallState{}
		}
	}
	return st, true
}
