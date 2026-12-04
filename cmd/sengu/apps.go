package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/kairos-io/sengu/pkg/flatpak"
)

// `sengu apps`: the user's Flatpak apps from Flathub, as Sengu System's
// Apps page shows them. The daily sengu-app-updates.timer (a user unit)
// runs `sengu apps update --auto`, which updates every pending app and
// runtime except an update that asks for more permissions, and records the
// run in $XDG_STATE_HOME/sengu/app-updates. On by default;
// $XDG_CONFIG_HOME/sengu/apps says auto=off when the user turned it off.
// See docs/superpowers/specs/2026-11-24-apps-page-design.md.

const appsUsage = `Usage: sengu apps [command]

Your apps from Flathub (flatpak --user). Sengu System's Apps page
installs, updates and removes them.

Commands:
  status            automatic updates and their last run (default)
  update            update every app and runtime now
  update --auto     the daily automatic run: skips the live system, a
                    metered connection and a battery below 30%, and holds
                    back an update that asks for more permissions
  auto [status|on|off]
                    automatic app updates (on unless you turn them off)
  job install ID | job update [REF...] | job remove [--delete-data] ID
                    one job of Sengu System's Apps page, which starts it
                    detached from its window: it holds the apps' state
                    file while it runs and leaves its outcome there
`

// The seams of the command, variables for the tests.
var (
	// appsLiveMarker is the live desktop's marker: an app installed there
	// is gone at the restart, so nothing runs.
	appsLiveMarker = "/run/sengu/live-desktop"
	// appsClient is the user's installation.
	appsClient = flatpak.New
	// appsEnv is NetworkManager and UPower on the system bus, as automatic
	// system updates ask them (envSkip).
	appsEnv = func() (autoEnvironment, func(), error) {
		conn, err := dbus.ConnectSystemBus()
		if err != nil {
			return nil, nil, err
		}
		return busAutoEnv{conn: conn}, func() { conn.Close() }, nil
	}
	appsNow = time.Now
	// appsRuntimeDir is where a job keeps its state and its outcome.
	appsRuntimeDir = func() string { return os.Getenv("XDG_RUNTIME_DIR") }
)

func cmdApps(args []string, stdout, stderr io.Writer) int {
	sub := "status"
	if len(args) > 0 {
		sub, args = args[0], args[1:]
	}
	switch sub {
	case "help", "-h", "--help":
		fmt.Fprint(stdout, appsUsage)
		return exitOK
	case "status", "update", "auto", "job":
	default:
		fmt.Fprintf(stderr, "sengu apps: unknown command %q\n\n%s", sub, appsUsage)
		return exitUsage
	}
	c := appsClient()
	if !c.Available() {
		fmt.Fprintln(stderr, "sengu: Flatpak is not on this system.")
		return exitError
	}
	switch sub {
	case "status":
		if len(args) != 0 {
			fmt.Fprintf(stderr, "sengu apps: status takes no arguments\n\n%s", appsUsage)
			return exitUsage
		}
		for _, l := range appsStatusLines(appsNow()) {
			fmt.Fprintln(stdout, l)
		}
		return exitOK
	case "auto":
		return cmdAppsAuto(args, stdout, stderr)
	case "job":
		return cmdAppsJob(c, args, stdout, stderr)
	}
	switch {
	case len(args) == 0:
		return appsUpdateAll(c, stdout, stderr)
	case len(args) == 1 && (args[0] == "--auto" || args[0] == "-auto"):
		return appsAutoRun(c, stdout, stderr)
	}
	fmt.Fprintf(stderr, "sengu apps: update takes only --auto\n\n%s", appsUsage)
	return exitUsage
}

func cmdAppsAuto(args []string, stdout, stderr io.Writer) int {
	sub := "status"
	if len(args) > 0 {
		sub, args = args[0], args[1:]
	}
	if len(args) != 0 {
		fmt.Fprintf(stderr, "sengu apps auto: %s takes no arguments\n\n%s", sub, appsUsage)
		return exitUsage
	}
	switch sub {
	case "status":
		fmt.Fprintln(stdout, appsStatusLines(appsNow())[0])
		return exitOK
	case "on", "off":
		if err := flatpak.SetAuto(sub == "on"); err != nil {
			fmt.Fprintln(stderr, "sengu: could not save the setting:", err)
			return exitError
		}
		if sub == "on" {
			fmt.Fprintln(stdout, "Automatic app updates are on. Once a day your apps update in the background; an update that asks for more permissions waits for you.")
		} else {
			fmt.Fprintln(stdout, "Automatic app updates are off. You are told when updates are ready.")
		}
		return exitOK
	}
	fmt.Fprintf(stderr, "sengu apps auto: unknown command %q\n\n%s", sub, appsUsage)
	return exitUsage
}

// appsStatusLines are the setting and the last automatic run.
func appsStatusLines(now time.Time) []string {
	out := []string{"Automatic app updates: off"}
	if flatpak.AutoEnabled() {
		out[0] = "Automatic app updates: on (once a day; an update that asks for more permissions waits for you)"
	}
	r, ok := flatpak.ReadLastRun()
	if !ok {
		return append(out, "Last run: never")
	}
	return append(out, "Last run "+time.Unix(r.Time, 0).In(now.Location()).Format("2 January 2006, 15:04")+": "+r.Text())
}

// cmdAppsJob is `sengu apps job`: an install, update or removal that
// Sengu System's Apps page started, in a program of its own so that it
// goes on after the window closes. It prints flatpak's lines for the
// window, keeps its progress in the state file for a window opened later,
// and leaves its outcome in the result file. A SIGTERM (the page's Cancel)
// stops flatpak. Its last line on a failure is what failed, alone.
func cmdAppsJob(c *flatpak.Client, args []string, stdout, stderr io.Writer) int {
	kind := ""
	if len(args) > 0 {
		kind, args = args[0], args[1:]
	}
	var start func() (flatpak.Process, error)
	st := flatpak.InstallState{Kind: kind, Progress: flatpak.Progress{Percent: -1, Step: 1, Steps: 1}}
	switch {
	case kind == flatpak.JobInstall && len(args) == 1:
		st.IDs = args
		start = func() (flatpak.Process, error) { return c.Install(args[0]) }
	case kind == flatpak.JobUpdate:
		st.IDs = args
		start = func() (flatpak.Process, error) { return c.Update(args...) }
	case kind == flatpak.JobRemove && len(args) == 1:
		st.IDs = args
		start = func() (flatpak.Process, error) { return c.Uninstall(args[0], false) }
	case kind == flatpak.JobRemove && len(args) == 2 && args[0] == "--delete-data":
		st.IDs = args[1:]
		start = func() (flatpak.Process, error) { return c.Uninstall(args[1], true) }
	default:
		fmt.Fprintf(stderr, "sengu apps: job takes install ID, update [REF...] or remove [--delete-data] ID\n\n%s", appsUsage)
		return exitUsage
	}
	dir := appsRuntimeDir()
	lock, err := beginAppsJob(dir, st, stderr)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}
	cancelled, err := runAppsJob(lock, start, stdout)
	r := flatpak.JobResult{Kind: kind, IDs: st.IDs, Cancelled: cancelled, Time: appsNow().Unix()}
	if err != nil {
		r.Err = err.Error()
	}
	if werr := flatpak.WriteJobResult(dir, r); werr != nil && dir != "" {
		fmt.Fprintln(stderr, "sengu: could not record the outcome:", werr)
	}
	lock.End()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}
	return exitOK
}

// runAppsJob runs flatpak for the job that holds lock: it prints its lines
// to out (nil: none), records its progress in the state file, and stops it
// on a SIGTERM or SIGINT. cancelled says the job was stopped that way. A
// SIGHUP is ignored: the job outlives its terminal.
func runAppsJob(lock *flatpak.InstallLock, start func() (flatpak.Process, error), out io.Writer) (cancelled bool, err error) {
	signal.Ignore(syscall.SIGHUP)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(sig)
	p, err := start()
	if err != nil {
		return false, err
	}
	stopped := make(chan bool, 1)
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-sig:
			p.Stop()
			stopped <- true
		case <-done:
		}
	}()
	r, last := flatpak.NewProgressReader(), flatpak.Progress{Percent: -1}
	for l := range p.Lines() {
		if out != nil {
			fmt.Fprintln(out, l)
		}
		pr := r.Line(l)
		if pr.Percent != last.Percent || pr.Step != last.Step || pr.Steps != last.Steps {
			last = pr
			_ = lock.SetProgress(pr)
		}
	}
	err = p.Wait()
	select {
	case cancelled = <-stopped:
	default:
	}
	return cancelled, err
}

// beginAppsJob takes the apps' state file for st. Only another job is an
// error: without a state file (no XDG_RUNTIME_DIR) the job still runs,
// unseen by a window opened later.
func beginAppsJob(dir string, st flatpak.InstallState, stderr io.Writer) (*flatpak.InstallLock, error) {
	lock, err := flatpak.BeginJob(dir, st)
	switch {
	case errors.Is(err, flatpak.ErrInstallBusy):
		return nil, err
	case err != nil:
		fmt.Fprintln(stderr, "sengu: no state file for the job:", err)
		return nil, nil
	}
	return lock, nil
}

// appsUpdateAll is `sengu apps update`: everything, the user asked. It
// holds the apps' state file, so the Apps page shows it and starts
// nothing else meanwhile.
func appsUpdateAll(c *flatpak.Client, stdout, stderr io.Writer) int {
	lock, err := beginAppsJob(appsRuntimeDir(), flatpak.InstallState{Kind: flatpak.JobUpdate, Progress: flatpak.Progress{Percent: -1, Step: 1, Steps: 1}}, stderr)
	if err != nil {
		fmt.Fprintln(stderr, "sengu:", err)
		return exitError
	}
	defer lock.End()
	if _, err := runAppsJob(lock, func() (flatpak.Process, error) { return c.Update() }, stdout); err != nil {
		fmt.Fprintln(stderr, "sengu:", err)
		return exitError
	}
	if err := c.RemoveUnused(context.Background()); err != nil {
		fmt.Fprintln(stderr, "sengu: removing unused runtimes:", err)
	}
	return exitOK
}

// appsSkip is why the automatic run does nothing now, "" to go ahead: the
// live desktop, the setting off, Flathub not set up, a metered connection,
// a low battery.
func appsSkip(c *flatpak.Client) string {
	if _, err := os.Stat(appsLiveMarker); err == nil {
		return "this is the live system"
	}
	if !flatpak.AutoEnabled() {
		return "automatic app updates are off"
	}
	env, done, err := appsEnv()
	if err != nil {
		return "could not reach the system bus (" + err.Error() + ")"
	}
	defer done()
	if why := envSkip(env); why != "" {
		return why
	}
	if !c.FlathubReady(context.Background()) {
		return "Flathub is not set up for this user"
	}
	return ""
}

// appsAutoRun is `sengu apps update --auto`: one automatic run, recorded
// for the Apps page.
func appsAutoRun(c *flatpak.Client, stdout, stderr io.Writer) int {
	r := flatpak.LastRun{Time: appsNow().Unix()}
	record := func() {
		if err := flatpak.WriteLastRun(r); err != nil {
			fmt.Fprintln(stderr, "sengu: could not record the run:", err)
		}
		fmt.Fprintln(stdout, "Automatic app updates: "+r.Text())
	}
	if why := appsSkip(c); why != "" {
		r.Result, r.Detail = flatpak.RunSkipped, why
		record()
		return exitOK
	}
	ctx := context.Background()
	// A failed refresh leaves the old catalog: versions and release notes
	// may lag, the updates do not.
	if err := c.RefreshAppstream(ctx); err != nil {
		fmt.Fprintln(stderr, "sengu: refreshing Flathub's catalog:", err)
	}
	ups, err := c.Updates(ctx)
	if err != nil {
		r.Result, r.Detail = flatpak.RunFailed, "could not list the updates: "+err.Error()
		record()
		return exitError
	}
	ready, held := flatpak.Split(c.Review(ctx, ups))
	for _, h := range held {
		r.Held = append(r.Held, flatpak.Held{Ref: h.Ref.String(), Name: orID(h.Name, h.Ref.ID), Why: flatpak.HeldWhy(h)})
	}
	if len(ready) == 0 {
		r.Result = flatpak.RunUpToDate
		record()
		return exitOK
	}
	refs := make([]string, len(ready))
	for i, p := range ready {
		refs[i] = p.Ref.String()
	}
	// The apps' state file: the Apps page shows the run, and a job of its
	// own or Sengu Welcome's batch makes the run wait for tomorrow.
	lock, err := beginAppsJob(appsRuntimeDir(), flatpak.InstallState{Kind: flatpak.JobUpdate, IDs: refs, Progress: flatpak.Progress{Percent: -1, Step: 1, Steps: 1}}, stderr)
	if err != nil {
		r.Result, r.Detail = flatpak.RunSkipped, "another app install or update was running"
		record()
		return exitOK
	}
	_, err = runAppsJob(lock, func() (flatpak.Process, error) { return c.Update(refs...) }, nil)
	lock.End()
	if err != nil {
		r.Result, r.Detail = flatpak.RunFailed, err.Error()
		record()
		return exitError
	}
	if err := c.RemoveUnused(ctx); err != nil {
		fmt.Fprintln(stderr, "sengu: removing unused runtimes:", err)
	}
	r.Result = flatpak.RunUpdated
	for _, p := range ready {
		r.Updated = append(r.Updated, orID(p.Name, p.Ref.ID))
	}
	record()
	return exitOK
}

func orID(name, id string) string {
	if name != "" {
		return name
	}
	return id
}
