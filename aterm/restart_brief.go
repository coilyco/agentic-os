package main

import (
	"fmt"
	"strings"
	"time"
)

// The first input of a seat resumed after its predecessor was lost, as to a host
// restart. Design: references/dead-seats.md in tooling-aterm-client.

const (
	// lossSlack is how long before a lost holder was found a killed job counts as its loss.
	lossSlack = time.Minute
	// restartSlack is how long before a boot an end still reads as the boot's doing.
	restartSlack     = 5 * time.Minute
	restartJobsNamed = 12
)

// lostPredecessor is the seat that last ran this conversation, when it ended unasked:
// no exit from its holder, or an end the host's last boot accounts for.
func lostPredecessor(entries []ledgerEntry, conversation string, live map[string]time.Time, boot time.Time) (ledgerEntry, bool) {
	if conversation == "" {
		return ledgerEntry{}, false
	}
	for index := len(entries) - 1; index >= 0; index-- {
		entry := entries[index]
		if entry.Conversation != conversation {
			continue
		}
		if started, ok := live[entry.Name]; ok && started.Equal(entry.Started) {
			return ledgerEntry{}, false
		}
		lost := entry.Lost || entry.Ended == nil || (restartedSince(entry, boot) && !entry.Ended.Before(boot.Add(-restartSlack)))
		return entry, lost
	}
	return ledgerEntry{}, false
}

func restartedSince(entry ledgerEntry, boot time.Time) bool {
	return !boot.IsZero() && entry.Started.Before(boot)
}

// launchShadow is the aos session code a launch names. aos marks the environment
// only inside the shadow, so the launch is the one place a daemon can read it.
func launchShadow(argv []string) string {
	inside := false
	for index, arg := range argv {
		switch {
		case arg == "_native-shadow":
			inside = true
		case inside && arg == "--":
			return ""
		case inside && arg == "--session-id" && index+1 < len(argv):
			return argv[index+1]
		}
	}
	return ""
}

// lossShutdown is from when only a completion ends a job of the lost session.
func lossShutdown(prior ledgerEntry, boot time.Time) time.Time {
	switch {
	case restartedSince(prior, boot):
		return boot.Add(-restartSlack)
	case prior.Ended != nil:
		return prior.Ended.Add(-lossSlack)
	}
	return time.Time{}
}

// restartBrief is what the seat about to be spawned is told first, or "". It runs
// before the spawn, while the predecessor's record is still on disk.
func (d *daemon) restartBrief(message frame, now time.Time) string {
	if d.ledgerDir == "" {
		return ""
	}
	var boot time.Time
	if up, ok := hostUptime(); ok {
		boot = now.Add(-up)
	}
	live := d.liveStarts()
	d.ledgerMu.Lock()
	entries := readLedger(d.ledgerDir)
	d.ledgerMu.Unlock()
	prior, lost := lostPredecessor(entries, harnessConversation(message.Seat, message.Argv), live, boot)
	if !lost {
		return ""
	}
	lines := []string{"Restart brief. Your last session's holder went away without an exit."}
	if restartedSince(prior, boot) {
		lines[0] = fmt.Sprintf("Restart brief. This host restarted at %s, and your last session did not survive it.",
			boot.UTC().Format(time.RFC3339))
	}
	lines = append(lines, "Every background job, watcher and scheduled wakeup of that session is dead.")
	lines = append(lines, d.shadowBrief(prior, launchShadow(message.Argv))...)
	successor := ledgerEntry{
		Name: prior.Name, Seat: message.Seat, Conversation: prior.Conversation,
		Home: homeOf(message.Env), Dirs: harnessDirsOf(message.Env),
	}
	lines = append(lines, jobsBrief(successor, prior, now, lossShutdown(prior, boot))...)
	return strings.Join(append(lines, "Check a path, a branch or a job before relying on anything from before."), "\n")
}

func (d *daemon) shadowBrief(prior ledgerEntry, successor string) []string {
	old := launchShadow(prior.Argv)
	if old == "" {
		return []string{"That session recorded no aos shadow, so check your working directory before using an earlier path."}
	}
	unknown := fmt.Sprintf("Your old shadow was aos session %s. Treat every path in it as gone, and look for committed work "+
		"on branch aos/%s/%s in the canonical checkouts.", old, prior.Seat, old)
	if d.recoverShadow == nil {
		return []string{unknown}
	}
	report, err := d.recoverShadow(old, successor, prior.Seat)
	if err != nil {
		d.logf("no shadow recovery report for %s: %v", prior.Name, err)
		return []string{unknown}
	}
	return []string{strings.TrimSpace(report)}
}

// jobsBrief names the background jobs the lost session left running. A resume asked
// from another environment may not see the transcript, so the old record's is next.
func jobsBrief(successor, prior ledgerEntry, until, shutdown time.Time) []string {
	if successor.Seat != "claude" {
		return []string{fmt.Sprintf("Treehouse cannot list the background jobs of a %s seat.", successor.Seat)}
	}
	path, err := transcriptPath(successor)
	if err != nil {
		path, err = transcriptPath(prior)
	}
	var jobs []backgroundJob
	if err == nil {
		jobs, err = claudeOpenJobs(path, prior.Started, until, shutdown)
	}
	switch {
	case err != nil:
		return []string{"Its background jobs could not be read from your transcript."}
	case len(jobs) == 0:
		return []string{"Your transcript shows no background job of that session still open."}
	}
	lines := []string{fmt.Sprintf("Background jobs that died with it (%d):", len(jobs))}
	for index, job := range jobs {
		if index == restartJobsNamed {
			lines = append(lines, fmt.Sprintf("* and %d more", len(jobs)-index))
			break
		}
		lines = append(lines, fmt.Sprintf("* %s (%s): %s", job.ID, job.Tool, job.Description))
	}
	return lines
}
