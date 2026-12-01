package main

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"
)

// TestWelcomeExecsTheApp: `sengu welcome ARGS` replaces itself with
// /usr/bin/sengu-welcome ARGS, so the app's exit code (2 for a bad page)
// is the command's. With no page it asks for "all", the whole flow without
// the login gate: a bare sengu-welcome is the stamp-gated login hook.
func TestWelcomeExecsTheApp(t *testing.T) {
	for _, tc := range []struct{ args, want []string }{
		{nil, []string{"all"}},
		{[]string{"apps"}, []string{"apps"}},
		{[]string{"--login"}, []string{"--login"}},
		{[]string{"--nonsense"}, []string{"--nonsense"}},
	} {
		args := tc.args
		var gotPath string
		var gotArgv []string
		old := execWelcome
		execWelcome = func(path string, argv, env []string) error {
			gotPath, gotArgv = path, argv
			return nil
		}
		var out, errb bytes.Buffer
		code := run(append([]string{"welcome"}, args...), strings.NewReader(""), &out, &errb)
		execWelcome = old
		if code != exitOK {
			t.Errorf("%v: exit %d, stderr %q", args, code, errb.String())
		}
		if gotPath != "/usr/bin/sengu-welcome" {
			t.Errorf("%v: exec %q", args, gotPath)
		}
		want := append([]string{"sengu-welcome"}, tc.want...)
		if !reflect.DeepEqual(gotArgv, want) {
			t.Errorf("%v: argv %q, want %q", args, gotArgv, want)
		}
	}
}

// TestWelcomeMissing: on an image without it (the agent, the server) the
// command says so and fails.
func TestWelcomeMissing(t *testing.T) {
	old := execWelcome
	defer func() { execWelcome = old }()
	execWelcome = func(string, []string, []string) error { return errors.New("no such file or directory") }
	var out, errb bytes.Buffer
	if code := run([]string{"welcome"}, strings.NewReader(""), &out, &errb); code != exitError {
		t.Errorf("exit %d, want %d", code, exitError)
	}
	if !strings.Contains(errb.String(), "sengu-welcome") {
		t.Errorf("stderr %q does not name sengu-welcome", errb.String())
	}
}

func TestWelcomeInUsage(t *testing.T) {
	if !strings.Contains(usage, "\n  welcome ") {
		t.Error("the usage text does not list welcome")
	}
}
