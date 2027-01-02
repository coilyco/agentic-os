package main

import (
	"crypto/ecdsa"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// sudoApproveCommand is the verb a root PAM shim runs inside sudo. It exits 0 only on a
// proof checked against root's key file. COI-6535, references/sudo-approval.md
const sudoApproveCommand = "sudo-approve"

const (
	exitSudoApproved    = 0
	exitSudoRefused     = 1
	exitSudoUnavailable = 2
)

// sudoApprover holds what a run needs, so a test can stand in for each edge.
type sudoApprover struct {
	user, keysPath, auditPath string
	uid                       int
	dial                      func(uid int) (net.Conn, error)
	parentArgs                func() ([]string, error)
	now                       func() time.Time
	host                      string
	stderr                    io.Writer
}

// runSudoApprove parses the shim's flags and returns an exit code, which is the whole
// result. It prints nothing on stdout.
func runSudoApprove(args []string, stderr io.Writer) int {
	approver := sudoApprover{stderr: stderr, now: time.Now, host: hostName(),
		dial: func(uid int) (net.Conn, error) {
			return net.DialTimeout("unix", filepath.Join("/tmp", "aterm-"+strconv.Itoa(uid), "daemon.sock"), 2*time.Second)
		},
		parentArgs: func() ([]string, error) { return processArgs(os.Getppid()) }}
	for i := 0; i+1 < len(args); i += 2 {
		switch args[i] {
		case "--user":
			approver.user = args[i+1]
		case "--uid":
			approver.uid, _ = strconv.Atoi(args[i+1])
		case "--keys":
			approver.keysPath = args[i+1]
		case "--audit":
			approver.auditPath = args[i+1]
		}
	}
	return approver.run()
}

// run never trusts the environment: the socket comes from the invoking uid the shim
// passes, and a seat's variables are not read.
func (a *sudoApprover) run() int {
	if a.user == "" || a.keysPath == "" || a.uid <= 0 {
		return exitSudoUnavailable
	}
	trusted, err := loadTrustedKeys(a.keysPath, os.Geteuid())
	if err != nil || len(trusted) == 0 {
		return exitSudoUnavailable
	}
	raw, err := a.dial(a.uid)
	if err != nil {
		return exitSudoUnavailable
	}
	c := newConn(raw)
	defer c.Close()
	if err := c.greet(); err != nil {
		return exitSudoUnavailable
	}
	what := a.what()
	client := make([]byte, sudoClientSize)
	if _, err := rand.Read(client); err != nil {
		return exitSudoUnavailable
	}
	started := a.now()
	fmt.Fprintf(a.stderr, "Waiting up to %d seconds for your phone to approve. Ctrl-C, or wait, to use Touch ID or your password.\n", int(sudoTTL.Seconds()))
	// The daemon answers at its own deadline, and this one is the asker's own.
	cut := time.AfterFunc(sudoTTL+5*time.Second, func() { _ = c.Close() })
	defer cut.Stop()
	reply, err := c.request(frame{Type: "approval_request",
		Request: &approvalRequest{Kind: sudoKind, What: what, Client: rawURL.EncodeToString(client)}})
	if err != nil {
		a.audit("refused", reply.Reason, "")
		fmt.Fprintln(a.stderr, "Phone approval not granted, so sudo asks the next way.")
		return exitSudoRefused
	}
	if err := verifySudoProof(reply.Proof, sudoWant{what: what, client: client, started: started}, trusted, a.now()); err != nil {
		a.audit("unverified", err.Error(), keyOf(reply.Proof))
		return exitSudoRefused
	}
	a.audit("approved", "", reply.Proof.KeyID)
	return exitSudoApproved
}

func keyOf(proof *approvalProof) string {
	if proof == nil {
		return ""
	}
	return proof.KeyID
}

// what is the one line the phone shows, from sudo's own argv, so a seat cannot word it.
func (a *sudoApprover) what() string {
	args, err := a.parentArgs()
	command := "a command"
	if err == nil && len(args) > 0 {
		command = strings.Join(args, " ")
	}
	text := fmt.Sprintf("Run as root on %s for %s: %s", a.host, a.user, command)
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)
	if runes := []rune(text); len(runes) > maxSudoWhat {
		text = string(runes[:maxSudoWhat-3]) + "..."
	}
	return text
}

// audit appends one line, with no challenge or signature in it.
func (a *sudoApprover) audit(outcome, reason, keyID string) {
	if a.auditPath == "" {
		return
	}
	file, err := os.OpenFile(a.auditPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer file.Close()
	line := fmt.Sprintf("%s sudo-approval user=%s outcome=%s key=%s", a.now().UTC().Format(time.RFC3339), a.user, outcome, keyID)
	if reason != "" {
		line += " reason=" + strings.Map(func(r rune) rune {
			if unicode.IsPrint(r) {
				return r
			}
			return ' '
		}, reason)
	}
	_, _ = fmt.Fprintln(file, line)
}

// loadTrustedKeys reads `<key_id> <base64url SPKI>` lines. The file and its directory
// must belong to owner and be writable by nobody else, or it is refused outright.
func loadTrustedKeys(path string, owner int) (map[string]*ecdsa.PublicKey, error) {
	for _, each := range []string{path, filepath.Dir(path)} {
		info, err := os.Stat(each)
		if err != nil {
			return nil, err
		}
		if info.Mode().Perm()&0o022 != 0 || fileOwner(info) != owner {
			return nil, fmt.Errorf("%s is not owned by uid %d and closed to others", each, owner)
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	keys := map[string]*ecdsa.PublicKey{}
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		der, err := rawURL.DecodeString(fields[1])
		if err != nil {
			return nil, errors.New("a trusted key is not base64url")
		}
		pub, err := parsePublicKey(der)
		if err != nil {
			return nil, err
		}
		keys[fields[0]] = pub
	}
	return keys, nil
}
