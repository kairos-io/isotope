package flatpak

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// One job at a time changes the user's installation, and it outlives the
// window that started it. Sengu Welcome installs the apps picked on its
// Apps page in the background; Sengu System's Apps page installs, updates
// and removes apps through `sengu apps job`, a program detached from the
// window; the daily `sengu apps update --auto` updates them. While a job
// runs it holds an exclusive flock on InstallStatePath and keeps its
// progress in that file, so Sengu System's Apps page can show the job
// after its own window has closed, and nothing starts a second one. The
// file goes when the job ends. A job of the Apps page also leaves its
// outcome in JobResultName, for a window that did not see it end.

// InstallStateName is the state file's name under $XDG_RUNTIME_DIR/sengu.
const InstallStateName = "apps-installing.json"

// ErrInstallBusy: another job holds the state file.
var ErrInstallBusy = errors.New("another app install or update is running")

// The kinds of job. Sengu Welcome's batch has none.
const (
	JobInstall = "install"
	JobUpdate  = "update"
	JobRemove  = "remove"
)

// InstallState is a running job: Sengu Welcome's batch (no Kind: the app
// IDs, how many are done, the one being installed), or an install, update
// or removal (Kind, and the app's ID when there is one), with the process
// that runs it.
type InstallState struct {
	Kind    string   `json:"kind,omitempty"`
	IDs     []string `json:"ids"`
	Done    int      `json:"done"`
	Total   int      `json:"total"`
	Current string   `json:"current,omitempty"`
	PID     int      `json:"pid"`
	// Progress is flatpak's progress in a job with a Kind; Percent -1
	// before the first line.
	Progress Progress `json:"progress"`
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
// writes its first state. ErrInstallBusy when another job holds it.
func BeginInstall(runtimeDir string, ids []string) (*InstallLock, error) {
	return BeginJob(runtimeDir, InstallState{IDs: ids, Total: len(ids)})
}

// BeginJob takes the state file in runtimeDir for the job st, as this
// process, and writes its first state. ErrInstallBusy when another job
// holds it.
func BeginJob(runtimeDir string, st InstallState) (*InstallLock, error) {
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
	st.IDs, st.PID = append([]string(nil), st.IDs...), os.Getpid()
	l := &InstallLock{f: f, st: st}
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

// SetProgress records flatpak's progress in a job.
func (l *InstallLock) SetProgress(pr Progress) error {
	if l == nil || l.f == nil {
		return nil
	}
	l.st.Progress = pr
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

// ReadInstall reports a job that holds the state file in runtimeDir,
// with its state. A file nobody holds (left by a job that was killed)
// is not a job. A state that cannot be read while the lock is held
// (being written) is a job with an empty state.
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

// JobResultName is the outcome of the last job of the Apps page, under
// $XDG_RUNTIME_DIR/sengu.
const JobResultName = "apps-job-result.json"

// JobResult is how a job of the Apps page ended: Err is what failed, ""
// when it worked; Cancelled when it was stopped.
type JobResult struct {
	Kind      string   `json:"kind"`
	IDs       []string `json:"ids,omitempty"`
	Err       string   `json:"error,omitempty"`
	Cancelled bool     `json:"cancelled,omitempty"`
	Time      int64    `json:"time"`
}

// JobResultPath is the result file in runtimeDir, "" without one.
func JobResultPath(runtimeDir string) string {
	if runtimeDir == "" {
		return ""
	}
	return filepath.Join(runtimeDir, "sengu", JobResultName)
}

// WriteJobResult keeps r for the window that shows the job's end. The job
// writes it before it lets the state file go.
func WriteJobResult(runtimeDir string, r JobResult) error {
	path := JobResultPath(runtimeDir)
	if path == "" {
		return errors.New("no XDG_RUNTIME_DIR")
	}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return writeFile(path, b)
}

// TakeJobResult reads the last job's outcome and removes it, so only one
// window reports it. ok is false when there is none.
func TakeJobResult(runtimeDir string) (JobResult, bool) {
	path := JobResultPath(runtimeDir)
	if path == "" {
		return JobResult{}, false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return JobResult{}, false
	}
	if os.Remove(path) != nil {
		return JobResult{}, false // another window took it
	}
	var r JobResult
	if json.Unmarshal(b, &r) != nil {
		return JobResult{}, false
	}
	return r, true
}

// StopJob asks the job that holds the state file in runtimeDir to stop
// (SIGTERM to its process group), if it is still the process pid.
func StopJob(runtimeDir string, pid int) error {
	st, ok := ReadInstall(runtimeDir)
	if !ok || pid <= 0 || st.PID != pid {
		return errors.New("the job has already ended")
	}
	return syscall.Kill(-pid, syscall.SIGTERM)
}
