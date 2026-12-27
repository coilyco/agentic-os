package main

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
)

// secretOutcome is how a secret ask ended. It names the path and never carries the value.
type secretOutcome struct {
	State  string
	Path   string
	Reason string
}

// askSecret shows a form to whoever is at a client and waits for its outcome (COI-5710).
func askSecret(ctx context.Context, path, note string) (secretOutcome, error) {
	token := strings.TrimSpace(os.Getenv(sessionTokenEnv))
	if token == "" {
		return secretOutcome{}, withExit(exitUsage, fmt.Errorf("%s is unset: a secret ask speaks for a session treehouse launched", sessionTokenEnv))
	}
	c, err := dialDaemon(false)
	if err != nil {
		return secretOutcome{}, withExit(exitMissing, err)
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	if !slices.Contains(c.features, secretFormFeature) {
		return secretOutcome{}, fmt.Errorf("the running treehouse daemon predates the secret form. It restarts on the upgraded binary after five idle minutes")
	}
	reply, err := c.request(frame{Type: "secret_ask", Token: token, SecretPath: path, Text: note})
	if err != nil {
		if reply.Code != 0 {
			return secretOutcome{}, withExit(reply.Code, err)
		}
		return secretOutcome{}, err
	}
	return secretOutcome{State: reply.State, Path: reply.SecretPath, Reason: reply.Text}, nil
}

func describeSecret(o secretOutcome) string {
	switch o.State {
	case "stored":
		return o.Reason
	default:
		return o.State + ": " + o.Reason + ". Nothing was stored"
	}
}
