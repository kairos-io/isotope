package main

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kairos-io/sengu/pkg/flatpak"
)

// heldRunner is a fakeRunner whose installs run until release is closed.
type heldRunner struct {
	*fakeRunner
	release chan struct{}
}

type heldProc struct {
	lines   chan string
	release chan struct{}
}

func (p heldProc) Lines() <-chan string { return p.lines }
func (p heldProc) Wait() error          { <-p.release; return nil }

func (h heldRunner) Start(name string, args ...string) (Process, error) {
	h.fakeRunner.Start(name, args...) // record the call
	l := make(chan string)
	close(l)
	return heldProc{l, h.release}, nil
}

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for i := 0; i < 400; i++ {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestInstallerKeepsItsStateForSenguSystem(t *testing.T) {
	dir := t.TempDir()
	h := heldRunner{&fakeRunner{}, make(chan struct{})}
	in := NewInstaller(h, nil)
	in.StateDir = dir
	in.Start([]string{"org.mozilla.firefox", vlc})
	waitUntil(t, "the state file", func() bool {
		st, ok := flatpak.ReadInstall(dir)
		return ok && st.Current == "org.mozilla.firefox" && st.Total == 2 && st.Done == 0
	})
	close(h.release)
	in.Wait()
	if _, ok := flatpak.ReadInstall(dir); ok {
		t.Error("the state file outlives the batch")
	}
}

func TestInstallerWithoutStateDirStillInstalls(t *testing.T) {
	r := &fakeRunner{}
	in := NewInstaller(r, nil)
	in.Start([]string{vlc})
	in.Wait()
	if ok, _, fin := in.Result(); !fin || len(ok) != 1 {
		t.Errorf("result %v %v", ok, fin)
	}
}

// notified records the notifications the UI sends.
type notified struct {
	mu   sync.Mutex
	sent [][2]string
}

func (n *notified) hook(s, b string) {
	n.mu.Lock()
	n.sent = append(n.sent, [2]string{s, b})
	n.mu.Unlock()
}

// installingOnReady is the flow on Ready while a batch is at done of total.
func installingOnReady(t *testing.T, done, total int) (*UI, *recorder, *notified) {
	t.Helper()
	u, rec := newRecorded(NewFlow(Sway), Sway)
	n := &notified{}
	u.hooks.Notify = n.hook
	u.appList = loadApps(t)
	u.installer = NewInstaller(online(), u.appList)
	u.installer.setProgress(done, total, vlc)
	to(u, PReady)
	return u, rec, n
}

func TestFinishWhileInstallingSaysTheAppsKeepInstalling(t *testing.T) {
	u, rec, n := installingOnReady(t, 1, 3)
	u.next()
	wantStamps(t, rec, StampAppsPending)
	if !rec.closed {
		t.Error("Finish must still close the window")
	}
	if len(n.sent) != 1 || n.sent[0][0] != "Your apps are still installing" ||
		!strings.HasPrefix(n.sent[0][1], "2 apps are still installing.") {
		t.Fatalf("notifications %q", n.sent)
	}
	// They all installed after the window closed: the stamp says done.
	u.installer.setFinished()
	u.SettleFinished()
	wantStamps(t, rec, StampAppsPending, StampDone)
	u.SettleFinished()
	wantStamps(t, rec, StampAppsPending, StampDone)
}

func TestFinishWhileInstallingKeepsAppsPendingOnAFailure(t *testing.T) {
	u, rec, _ := installingOnReady(t, 0, 1)
	u.next()
	u.installer.setFinished()
	u.installer.mu.Lock()
	u.installer.failed = []string{vlc}
	u.installer.mu.Unlock()
	u.SettleFinished()
	wantStamps(t, rec, StampAppsPending)
}

func TestSkipWhileInstallingSettlesToSkipped(t *testing.T) {
	u, rec, n := installingOnReady(t, 0, 1)
	rec.requestClose()
	u.answerSkip(true)
	wantStamps(t, rec, StampAppsPending)
	if len(n.sent) != 1 || !strings.HasPrefix(n.sent[0][1], "1 app is still installing.") {
		t.Fatalf("notifications %q", n.sent)
	}
	u.installer.setFinished()
	u.SettleFinished()
	wantStamps(t, rec, StampAppsPending, StampSkipped)
}

func TestFinishAfterTheInstallsSendsNoNotice(t *testing.T) {
	u, rec, n := installingOnReady(t, 3, 3)
	u.installer.setFinished()
	u.next()
	wantStamps(t, rec, StampDone)
	if len(n.sent) != 0 {
		t.Errorf("notifications %q", n.sent)
	}
	u.SettleFinished()
	wantStamps(t, rec, StampDone)
}
