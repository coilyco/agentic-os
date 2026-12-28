package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// A host opts in by naming the oom_score_adj its seats run at (COI-5932). Unset, a seat
// starts at the score the daemon has, as before.
const (
	seatOOMScoreEnv = "TREEHOUSE_SEAT_OOM_SCORE_ADJ"
	ownOOMScorePath = "/proc/self/oom_score_adj"
)

// seatOOMScore is the score to write, empty when this host does not set one. A value the
// kernel would refuse is reported here, so a typo is not mistaken for a working setting.
func seatOOMScore(goos, raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if goos != "linux" || raw == "" {
		return "", nil
	}
	score, err := strconv.Atoi(raw)
	if err != nil || score < -1000 || score > 1000 {
		return "", fmt.Errorf("%s=%q is not a whole number from -1000 to 1000", seatOOMScoreEnv, raw)
	}
	return strconv.Itoa(score), nil
}

// raiseSeatOOMScore writes the score into the holder's own oom_score_adj before the seat
// forks, so the seat tree inherits it and the daemon, a separate process, ranks below.
func raiseSeatOOMScore(goos, raw, path string) error {
	score, err := seatOOMScore(goos, raw)
	if err != nil || score == "" {
		return err
	}
	if err := os.WriteFile(path, []byte(score), 0o600); err != nil {
		return fmt.Errorf("set the seat OOM score to %s: %w", score, err)
	}
	return nil
}
