package appearance

import (
	"context"
	"os/exec"
	"strings"
	"sync"
)

// fakeRunner answers commands from a table and records them. A command
// whose line contains a key of fail exits 1.
type fakeRunner struct {
	mu    sync.Mutex
	out   map[string]string
	fail  []string
	calls []string
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	l := strings.Join(append([]string{name}, args...), " ")
	f.mu.Lock()
	f.calls = append(f.calls, l)
	f.mu.Unlock()
	for _, s := range f.fail {
		if strings.Contains(l, s) {
			return nil, &exec.ExitError{}
		}
	}
	return []byte(f.out[l]), nil
}

func (f *fakeRunner) Start(name string, args ...string) (Process, error) { return nil, nil }

func (f *fakeRunner) called() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}
