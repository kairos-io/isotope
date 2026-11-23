package core

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// GithubKeysURL is where a GitHub user's public SSH keys are, the file
// cloud-config's github:NAME import reads. The tests point it at a fake.
var GithubKeysURL = "https://github.com/%s.keys"

// ErrGithubNoUser is a name GitHub does not know.
var ErrGithubNoUser = errors.New("no GitHub user of that name")

// HTTPDoer is the part of *http.Client the key lookup uses.
type HTTPDoer interface {
	Do(*http.Request) (*http.Response, error)
}

// CountGithubKeys is how many public SSH keys the GitHub user name has, so
// the installer can say "3 keys found" before the install imports them.
// A name GitHub does not know is ErrGithubNoUser; any other failure means
// GitHub could not be asked. Neither stops the install: the keys are
// optional.
func CountGithubKeys(ctx context.Context, c HTTPDoer, name string) (int, error) {
	keys, err := FetchGithubKeys(ctx, c, name)
	return len(keys), err
}

// FetchGithubKeys returns the public SSH keys of the GitHub user name, one
// entry per key line. The installer writes them into the cloud-config as key
// text: a `github:NAME` entry is fetched at boot, in the network stage, which
// can run before the boot stage has created the user (the Reform, with its
// slow initrd, loses that race) and yip drops the error, so the machine
// comes up with no authorized_keys. Errors are those of CountGithubKeys.
func FetchGithubKeys(ctx context.Context, c HTTPDoer, name string) ([]string, error) {
	if err := ValidateGithub(name); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf(GithubKeysURL, name), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, ErrGithubNoUser
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("github: %s", resp.Status)
	}
	var keys []string
	sc := bufio.NewScanner(io.LimitReader(resp.Body, 1<<20))
	sc.Buffer(make([]byte, 0, 64*1024), 64*1024)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(l, "ssh-") || strings.HasPrefix(l, "ecdsa-") || strings.HasPrefix(l, "sk-") {
			keys = append(keys, l)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return keys, nil
}

// GithubKeysText is the result of CountGithubKeys in the installer's words,
// and whether it is good news (keys found) or a warning.
func GithubKeysText(n int, err error) (string, bool) {
	switch {
	case errors.Is(err, ErrGithubNoUser):
		return "No GitHub user of that name. You can go on without keys.", false
	case err != nil:
		return "Could not reach GitHub to check the name. You can go on.", false
	case n == 0:
		return "No keys for that name. You can go on without keys.", false
	case n == 1:
		return "1 key found", true
	}
	return strconv.Itoa(n) + " keys found", true
}
