package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/coilyco/agentic-os/aos-cli/roles"
	"github.com/urfave/cli/v3"
)

// sweepRecord is an open tracker record as `treehouse sweep` reads it. Texts are the
// record's description and comments, oldest first, which is where seats name themselves.
type sweepRecord struct {
	ID    string   `json:"id"`
	Title string   `json:"title"`
	State string   `json:"state"`
	URL   string   `json:"url,omitempty"`
	Texts []string `json:"texts"`
}

// orphanedRecord is an open record whose owner seat is not live.
type orphanedRecord struct {
	sweepRecord
	Owner string     `json:"owner"`
	Ended *time.Time `json:"ended,omitempty"`
	// Unverified is an owner this host's ledger never held, so only the hosts checked
	// say it is not live. A host that was down could still be running it.
	Unverified bool `json:"unverified,omitempty"`
}

var (
	// seatToken is a hyphenated word, kept only when it names a seat the host has held.
	seatToken = regexp.MustCompile(`[a-z][a-z0-9]*(?:-[a-z0-9]+)+`)
	// seatSpoken is how a seat signs a comment, a role slug then its identity.
	seatSpoken = regexp.MustCompile(`\b([a-z][a-z0-9]*(?:-[a-z0-9]+)*) ([A-Z][a-z]+(?: [A-Z][a-z]+)?)\b`)
)

// openStates are the tracker states that mean someone is working on a record.
var openStates = map[string]bool{"in progress": true, "in review": true}

// seatNamer says whether a name is a seat: one this host held, or a role slug then
// adjective and animal, which a seat that ended on another host still reads as.
type seatNamer func(name string) bool

func newSeatNamer(known map[string]*time.Time, live []roles.Role) seatNamer {
	shaped := regexp.MustCompile(`^[a-z]+-[a-z]+(?:-[0-9]+)?$`)
	return func(name string) bool {
		if _, ok := known[name]; ok {
			return true
		}
		for _, role := range live {
			if rest, found := strings.CutPrefix(name, role.Slug+"-"); found && shaped.MatchString(rest) {
				return true
			}
		}
		return false
	}
}

// seatMentions are the seats a text names, in order of appearance.
func seatMentions(text string, isSeat seatNamer) []string {
	type hit struct {
		at   int
		name string
	}
	var hits []hit
	for _, span := range seatToken.FindAllStringIndex(text, -1) {
		if name := text[span[0]:span[1]]; isSeat(name) {
			hits = append(hits, hit{span[0], name})
		}
	}
	for _, match := range seatSpoken.FindAllStringSubmatchIndex(text, -1) {
		name := sessionName(text[match[4]:match[5]], text[match[2]:match[3]], "")
		if isSeat(name) {
			hits = append(hits, hit{match[0], name})
		}
	}
	for i := 1; i < len(hits); i++ {
		for j := i; j > 0 && hits[j].at < hits[j-1].at; j-- {
			hits[j], hits[j-1] = hits[j-1], hits[j]
		}
	}
	names := make([]string, len(hits))
	for index, h := range hits {
		names[index] = h.name
	}
	return names
}

// orphanedRecords lists open records whose owner (first seat in the newest text naming
// one) is not live. known maps seat names to their end, nil while running.
func orphanedRecords(records []sweepRecord, known map[string]*time.Time, list []roles.Role, live map[string]bool) []orphanedRecord {
	isSeat := newSeatNamer(known, list)
	var orphans []orphanedRecord
	for _, record := range records {
		if !openStates[strings.ToLower(strings.TrimSpace(record.State))] {
			continue
		}
		for index := len(record.Texts) - 1; index >= 0; index-- {
			names := seatMentions(record.Texts[index], isSeat)
			if len(names) == 0 {
				continue
			}
			if owner := names[0]; !live[owner] {
				_, held := known[owner]
				orphans = append(orphans, orphanedRecord{sweepRecord: record, Owner: owner, Ended: known[owner], Unverified: !held})
			}
			break
		}
	}
	return orphans
}

func thisHostName() string {
	name, err := os.Hostname()
	if err != nil || name == "" {
		return "this host"
	}
	return strings.SplitN(name, ".", 2)[0]
}

// sweepSeats is every seat name this host has held, from its ledger and its live seats.
func sweepSeats(ledger []ledgerEntry, live map[string]bool) map[string]*time.Time {
	known := map[string]*time.Time{}
	for _, entry := range ledger {
		known[entry.Name] = entry.Ended
	}
	for name := range live {
		if _, ok := known[name]; !ok {
			known[name] = nil
		}
	}
	return known
}

// describeOrphans is the sweep's report, one record per line. checked names the hosts
// whose live seats it was compared with.
func describeOrphans(orphans []orphanedRecord, checked []string) string {
	if len(orphans) == 0 {
		return "no open record has an owner seat that is gone or unverified"
	}
	unverified := 0
	for _, o := range orphans {
		if o.Unverified {
			unverified++
		}
	}
	lines := []string{fmt.Sprintf("%d open records with an owner seat not live (%d gone, %d unverified), hosts checked: %s:",
		len(orphans), len(orphans)-unverified, unverified, strings.Join(checked, ", "))}
	for _, o := range orphans {
		status := "gone"
		if o.Ended != nil {
			status += ", ended " + o.Ended.UTC().Format("2006-01-02")
		}
		if o.Unverified {
			status = "unverified, not in this host's ledger and live on none of those hosts"
		}
		lines = append(lines, fmt.Sprintf("* %s %s - %s - %s (%s) %s", o.ID, o.State, o.Title, o.Owner, status, o.URL))
	}
	return strings.Join(lines, "\n")
}

func newSweepCommand() *cli.Command {
	return &cli.Command{
		Name:  "sweep",
		Usage: "list open tracker records whose owner seat no longer exists",
		Description: "Reads records as JSON, `[{\"id\",\"title\",\"state\",\"url\",\"texts\":[...]}]` with texts oldest first,\n" +
			"from --records (a file, or - for stdin). A record is open when it is In Progress or In Review.\n" +
			"Its owner is the first seat named in its newest text that names one. A seat counts as gone\n" +
			"when no live session on any linked host answers to it. A seat this host's ledger never held is\n" +
			"listed as unverified, with the hosts checked, since a host that is down could still run it. --post sends the list.",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "records", Usage: "file of open records as JSON, or - for stdin", Required: true},
			&cli.StringFlag{Name: "post", Usage: "send the list to this target, such as a prod-director seat"},
			&cli.BoolFlag{Name: "json", Usage: "print the orphaned records as JSON"},
		},
		Action: func(_ context.Context, cmd *cli.Command) error {
			var raw []byte
			var err error
			if path := cmd.String("records"); path == "-" {
				raw, err = io.ReadAll(io.LimitReader(os.Stdin, 8<<20))
			} else {
				raw, err = os.ReadFile(path)
			}
			if err != nil {
				return err
			}
			var records []sweepRecord
			if err := json.Unmarshal(raw, &records); err != nil {
				return withExit(exitUsage, fmt.Errorf("--records should hold a JSON list of records: %w", err))
			}
			views, features, err := listLive()
			if err != nil {
				return err
			}
			live := map[string]bool{}
			for _, view := range views {
				live[view.Name] = true
			}
			checked := []string{thisHostName()}
			for _, seat := range remoteOf(features) {
				live[seat.Name] = true
				if seat.Host != "" && !slices.Contains(checked, seat.Host) {
					checked = append(checked, seat.Host)
				}
			}
			table, err := roles.Load()
			if err != nil {
				return err
			}
			orphans := orphanedRecords(records, sweepSeats(readLedger(ledgerDir()), live), table.Roles, live)
			writer := cmd.Root().Writer
			if cmd.Bool("json") {
				encoded, _ := json.MarshalIndent(orphans, "", "  ")
				_, err = fmt.Fprintf(writer, "%s\n", encoded)
			} else {
				_, err = fmt.Fprintln(writer, describeOrphans(orphans, checked))
			}
			if err != nil || cmd.String("post") == "" || len(orphans) == 0 {
				return err
			}
			_, err = sendMessage(cmd.String("post"), describeOrphans(orphans, checked), sendOptions{})
			return err
		},
	}
}
