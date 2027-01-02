package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
)

var errFollowing = errors.New("this daemon follows the passkeys another one publishes, so enroll or revoke there")

// newFollowingStore is a read-only store that tracks the file a secret mount holds.
func newFollowingStore(path, rpID string, origins []string, appOrigins ...string) (*passkeyStore, error) {
	store, err := newPasskeyStore("", rpID, origins, appOrigins...)
	if err != nil {
		return nil, err
	}
	store.follow = path
	store.mu.Lock()
	store.sync()
	store.mu.Unlock()
	return store, nil
}

// sync reloads the followed file when it changed. The caller holds s.mu. A missing file
// honors no passkey, and one that will not parse keeps what is held.
func (s *passkeyStore) sync() {
	if s.follow == "" {
		return
	}
	info, err := os.Stat(s.follow)
	if errors.Is(err, os.ErrNotExist) {
		s.user, s.followed = passkeyUser{}, ""
		return
	}
	if err != nil {
		return
	}
	stamp := fmt.Sprintf("%d:%d", info.ModTime().UnixNano(), info.Size())
	if stamp == s.followed {
		return
	}
	raw, err := os.ReadFile(s.follow)
	if err != nil {
		return
	}
	var user passkeyUser
	if json.Unmarshal(raw, &user) != nil {
		return
	}
	s.user, s.followed = user, stamp
}

// publishedPasskeys is the store without attestation, which a login never reads.
// An empty store publishes a revoke.
func publishedPasskeys(raw []byte) ([]byte, error) {
	var user passkeyUser
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &user); err != nil {
			return nil, err
		}
	}
	for i := range user.Credentials {
		user.Credentials[i].Attestation = webauthn.CredentialAttestation{}
	}
	return json.Marshal(&user)
}

// putSSM writes the value through a mode 600 file, so it stays out of argv.
func putSSM(name string, value []byte) error { return putSSMValue(name, value, true) }

// putSSMValue writes the value through a mode 600 file, so it stays out of argv. Without
// overwrite an existing parameter is refused.
func putSSMValue(name string, value []byte, overwrite bool) error {
	aws, err := awsCLI()
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "aterm-passkeys")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "value")
	if err := os.WriteFile(file, value, 0o600); err != nil {
		return err
	}
	args := []string{"ssm", "put-parameter", "--region", "us-east-1", "--name", name, "--type", "SecureString", "--tier", "Intelligent-Tiering", "--value", "file://" + file}
	if overwrite {
		args = append(args, "--overwrite")
	}
	out, err := exec.Command(aws, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("aws ssm put-parameter %s: %v: %s", name, err, out)
	}
	return nil
}

// publishPasskeys puts this host's stored passkeys, or an empty store once revoked,
// where replicas follow them.
func publishPasskeys(name string) error {
	raw, err := os.ReadFile(passkeyStatePath())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	value, err := publishedPasskeys(raw)
	if err != nil {
		return err
	}
	return putSSM(name, value)
}

// storeStamp is the passkey file's change marker, empty when there is none.
func storeStamp() string {
	info, err := os.Stat(passkeyStatePath())
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d:%d", info.ModTime().UnixNano(), info.Size())
}

// waitForEnrollment returns once the stored passkeys change, or after the code's life.
func waitForEnrollment(before string, life time.Duration) bool {
	deadline := time.Now().Add(life)
	for time.Now().Before(deadline) {
		if storeStamp() != before {
			return true
		}
		time.Sleep(2 * time.Second)
	}
	return false
}

// ssmFollowPrefix makes --passkeys-from name the parameter itself, for a follower with no
// secret mount, such as a Mac following kai-server's pod.
const ssmFollowPrefix = "ssm:"

// ssmFollowInterval is also the revoke lag on such a follower.
const ssmFollowInterval = time.Minute

var errParameterNotFound = errors.New("the parameter does not exist")

// getSSM reads a SecureString through the aws CLI. A test swaps it.
var getSSM = func(name string) ([]byte, error) {
	aws, err := exec.LookPath("aws")
	if err != nil {
		return nil, errors.New("aws is not on PATH here")
	}
	cmd := exec.Command(aws, "ssm", "get-parameter", "--region", "us-east-1", "--name", name,
		"--with-decryption", "--query", "Parameter.Value", "--output", "text")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if strings.Contains(stderr.String(), "ParameterNotFound") {
		return nil, errParameterNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("aws ssm get-parameter %s: %v: %s", name, err, strings.TrimSpace(stderr.String()))
	}
	return bytes.TrimSpace(out), nil
}

// followedSSMPath is the copy an ssm: follower's store reads.
func followedSSMPath() string {
	return filepath.Join(filepath.Dir(ledgerDir()), "passkeys-followed.json")
}

// refreshFollowed copies the parameter to the followed file. A parameter that is gone
// removes the file, so nothing is honored. Any other failure keeps what the file holds.
func refreshFollowed(name, file string) error {
	value, err := getSSM(name)
	if errors.Is(err, errParameterNotFound) {
		if rmErr := os.Remove(file); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			return rmErr
		}
		return err
	}
	if err != nil {
		return err
	}
	if current, readErr := os.ReadFile(file); readErr == nil && bytes.Equal(current, value) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, value, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}

// ssmStaleAfter is how long reads may fail before the follower warns that a revoke no
// longer reaches this host, as when the aws session behind them expired.
const ssmStaleAfter = 15 * time.Minute

// followSSM refreshes the file for the daemon's life.
func followSSM(name, file string, first error, logf func(string, ...any)) {
	w := ssmFollowWatch{name: name, logf: logf}
	w.report(first, time.Now())
	for now := range time.Tick(ssmFollowInterval) {
		w.report(refreshFollowed(name, file), now)
	}
}

// ssmFollowWatch logs a failure once per change, and once more when it has lasted
// ssmStaleAfter.
type ssmFollowWatch struct {
	name, last   string
	failingSince time.Time
	warnedStale  bool
	logf         func(string, ...any)
}

func (w *ssmFollowWatch) report(err error, now time.Time) {
	if errors.Is(err, errParameterNotFound) {
		if w.last != err.Error() {
			w.logf("%s does not exist, so no passkey is honored", w.name)
		}
		w.last, w.failingSince, w.warnedStale = err.Error(), time.Time{}, false
		return
	}
	if err == nil {
		if !w.failingSince.IsZero() {
			w.logf("the passkeys from %s refresh again", w.name)
		}
		w.last, w.failingSince, w.warnedStale = "", time.Time{}, false
		return
	}
	if w.failingSince.IsZero() {
		w.failingSince = now
	}
	if msg := err.Error(); msg != w.last {
		w.logf("cannot refresh the passkeys from %s, so the copy held stays: %v", w.name, err)
		w.last = msg
	}
	if !w.warnedStale && now.Sub(w.failingSince) >= ssmStaleAfter {
		w.logf("WARNING: the passkeys from %s have not refreshed for %s, so a revoke there does not reach this host", w.name, now.Sub(w.failingSince).Round(time.Minute))
		w.warnedStale = true
	}
}
