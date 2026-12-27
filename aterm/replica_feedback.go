package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// A feedback report is copied to every peer so a seat there can file it when its host is
// down (COI-5810). See references/feedback.md.
const (
	feedbackReplicaFile = "replica-feedback.json"
	feedbackPeersDir    = "feedback-peers"
	meshFeedbackFile    = "mesh_feedback_file"
	reportKeyPrefix     = "report/"
)

// feedbackTakeover is how long a report waits unhanded, with its host unlinked, before a
// peer hands it to its own seat. Tests shorten it.
var feedbackTakeover = 10 * time.Minute

// feedbackWatch is how often a peer looks for reports to take over.
var feedbackWatch = time.Minute

var (
	feedbackRecordID = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}-[0-9a-f]{6}$`)
	feedbackFileName = regexp.MustCompile(`^image-[0-9]{1,2}\.(png|jpg|gif|webp)$`)
	feedbackOrigin   = regexp.MustCompile(`^[a-z0-9_-]{1,63}$`)
)

// feedbackEntry is one report as the set holds it, and the host whose disk has the files.
type feedbackEntry struct {
	Origin string         `json:"origin"`
	Report feedbackReport `json:"report"`
}

// publishFeedback puts a report in the set, or its newer state once a seat took it.
func (d *daemon) publishFeedback(origin string, report *feedbackReport) {
	value, err := json.Marshal(feedbackEntry{Origin: origin, Report: *report})
	if err == nil {
		_, err = d.feedbackSet.put(reportKeyPrefix+report.ID, value)
	}
	if err != nil {
		d.logf("feedback %s was kept but could not be copied to peers: %v", report.ID, err)
	}
}

// reports are the set's entries, decoded and checked.
func (d *daemon) reports() []feedbackEntry {
	var out []feedbackEntry
	for _, entry := range d.feedbackSet.live() {
		var held feedbackEntry
		if json.Unmarshal(entry.Value, &held) != nil || entry.Key != reportKeyPrefix+held.Report.ID ||
			!feedbackRecordID.MatchString(held.Report.ID) || !feedbackOrigin.MatchString(held.Origin) {
			continue
		}
		out = append(out, held)
	}
	return out
}

// peerFeedbackDir is where a peer's report is kept on this host, apart from this host's.
func (d *daemon) peerFeedbackDir(held feedbackEntry) string {
	return filepath.Join(filepath.Dir(d.feedbackDir), feedbackPeersDir, held.Origin, held.Report.ID)
}

// publishOwnFeedback copies the reports on this host's disk that the set lacks, which is
// every report written before replication, and every one a restart left unpublished.
func (d *daemon) publishOwnFeedback() {
	files, _ := filepath.Glob(filepath.Join(d.feedbackDir, "*", feedbackReportFile))
	for _, file := range files {
		raw, err := os.ReadFile(file)
		var report feedbackReport
		if err != nil || json.Unmarshal(raw, &report) != nil || report.ID != filepath.Base(filepath.Dir(file)) {
			continue
		}
		if _, held := d.feedbackSet.get(reportKeyPrefix + report.ID); !held {
			d.publishFeedback(d.replicaName(), &report)
		}
	}
}

// feedbackReplicated runs after a peer's entries changed the set.
func (d *daemon) feedbackReplicated(changed []replicaEntry) {
	if d.feedbackDir == "" {
		return
	}
	d.syncFeedback()
}

// syncFeedback brings this host's disk level with the set: it keeps peers' reports, and
// marks this host's own as handed when a peer took one.
func (d *daemon) syncFeedback() {
	self := d.replicaName()
	for _, held := range d.reports() {
		if held.Origin == self {
			d.markTaken(held)
			continue
		}
		d.keepPeerReport(held)
	}
}

// markTaken records on disk that a peer handed this host's report to a seat, so this
// host does not hand it a second time.
func (d *daemon) markTaken(held feedbackEntry) {
	if held.Report.Handed == "" {
		return
	}
	dir := filepath.Join(d.feedbackDir, held.Report.ID)
	raw, err := os.ReadFile(filepath.Join(dir, feedbackReportFile))
	var local feedbackReport
	if err != nil || json.Unmarshal(raw, &local) != nil || local.Handed != "" {
		return
	}
	d.feedback.mu.Lock()
	defer d.feedback.mu.Unlock()
	local.Handed, local.Seat = held.Report.Handed, held.Report.Seat
	if err := writeReport(dir, &local); err != nil {
		d.logf("feedback %s was handed by a peer but its record could not be marked: %v", local.ID, err)
	}
}

// keepPeerReport writes a peer's report and the screenshots it can fetch under this
// host's state, which is what a seat here is pointed at.
func (d *daemon) keepPeerReport(held feedbackEntry) {
	dir := d.peerFeedbackDir(held)
	if err := os.MkdirAll(dir, imageDirPerm); err != nil {
		d.logf("could not keep peer feedback %s: %v", held.Report.ID, err)
		return
	}
	report := held.Report
	var present []string
	for _, name := range report.Images {
		if !feedbackFileName.MatchString(name) {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil && !d.fetchFeedbackFile(held, dir, name) {
			continue
		}
		present = append(present, name)
	}
	report.Images = present
	if report.Images == nil {
		report.Images = []string{}
	}
	d.feedback.mu.Lock()
	defer d.feedback.mu.Unlock()
	if err := writeReport(dir, &report); err != nil {
		d.logf("could not keep peer feedback %s: %v", report.ID, err)
	}
}

// fetchFeedbackFile asks the host that took a report for one screenshot.
func (d *daemon) fetchFeedbackFile(held feedbackEntry, dir, name string) bool {
	link := d.mesh.link(held.Origin)
	if link == nil {
		return false
	}
	reply, err := link.call(frame{Type: meshFeedbackFile, Record: held.Report.ID, Name: name}, meshPace.call)
	if err != nil {
		return false
	}
	extension, ok := sniffImage(reply.Data)
	if !ok || len(reply.Data) > maxImageBytes || extension != filepath.Ext(name) && !(extension == ".jpeg" && filepath.Ext(name) == ".jpg") {
		return false
	}
	if err := writeNewFile(filepath.Join(dir, name), reply.Data); err != nil && !os.IsExist(err) {
		d.logf("could not keep a screenshot of feedback %s: %v", held.Report.ID, err)
		return false
	}
	return true
}

// meshFeedbackServed answers a peer's request for one screenshot of a report this host
// took. Only this host's own reports are served, never a copy of a third host's.
func (d *daemon) meshFeedbackServed(message frame) frame {
	if d.feedbackDir == "" || !feedbackRecordID.MatchString(message.Record) || !feedbackFileName.MatchString(message.Name) {
		return frame{Error: "this daemon holds no such screenshot", Code: exitUsage}
	}
	data, err := os.ReadFile(filepath.Join(d.feedbackDir, message.Record, message.Name))
	if err != nil || len(data) > maxImageBytes {
		return frame{Error: "this daemon holds no such screenshot", Code: exitUsage}
	}
	return frame{Data: data, Name: message.Name}
}

// takeOverFeedback hands a peer's report to a seat here when none has taken it and its
// host stays unlinked past feedbackTakeover.
func (d *daemon) takeOverFeedback(now time.Time) {
	self := d.replicaName()
	for _, held := range d.reports() {
		if held.Origin == self || held.Report.Handed != "" || d.mesh.link(held.Origin) != nil {
			continue
		}
		if received, err := time.Parse(time.RFC3339, held.Report.Received); err != nil || now.Sub(received) < feedbackTakeover {
			continue
		}
		report := held.Report
		d.keepPeerReport(held)
		d.handFeedbackIn(d.peerFeedbackDir(held), held.Origin, &report, true)
	}
}

// watchFeedback keeps peers' reports and takes over the ones a down host left.
func (d *daemon) watchFeedback(done <-chan struct{}) {
	defer d.guard("feedback watch")
	tick := time.NewTicker(feedbackWatch)
	defer tick.Stop()
	for {
		select {
		case <-done:
			return
		case now := <-tick.C:
			d.syncFeedback()
			d.takeOverFeedback(now)
		}
	}
}

func (d *daemon) loadFeedbackReplica() {
	if d.feedbackDir == "" {
		return
	}
	path := filepath.Join(filepath.Dir(d.feedbackDir), feedbackReplicaFile)
	if err := d.feedbackSet.load(path); err != nil {
		d.logf("peers' feedback starts empty: %v", err)
	}
	d.publishOwnFeedback()
}
