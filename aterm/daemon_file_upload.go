package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// fileUploadFeature is how a client knows the daemon answers `file_upload`, and
// reads file_max_bytes in welcome. See references/file-upload.md.
const fileUploadFeature = "file-upload"

// fileMaxEnv sets the most bytes one uploaded file holds, from the environment or
// daemon.env.
const fileMaxEnv = "ATERM_FILE_MAX_BYTES"

const (
	defaultFileMax int64 = 100_000_000
	// maxOpenUploads bounds the unfinished uploads one seat holds, oldest dropped.
	maxOpenUploads = 32
	// uploadPartPrefix opens a partial file's name. A finished name never starts
	// with a dot, so the two cannot meet.
	uploadPartPrefix = ".upload-"
	maxUploadName    = 120
	maxUploadExt     = 32
)

// The reasons a file_upload refusal names, beside too_large, session_unknown and
// the typing guard's.
const (
	reasonUploadUnknown = "upload_unknown"
	reasonBadOffset     = "bad_offset"
	reasonDiskFull      = "disk_full"
)

// partialUpload is one file still arriving. size is what the first piece declared
// and offset what is on disk. The session's imageMu guards it.
type partialUpload struct {
	part, final  string
	size, offset int64
	wrote        time.Time
}

var unsafeUploadChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// safeUploadName reduces a client's name to one that pastes without escaping,
// keeping its extension so a seat can tell what the file is.
func safeUploadName(name string) string {
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	name = strings.TrimLeft(unsafeUploadChars.ReplaceAllString(name, "_"), ".")
	if name == "" {
		return "file"
	}
	if len(name) <= maxUploadName {
		return name
	}
	extension := filepath.Ext(name)
	if len(extension) > maxUploadExt {
		extension = ""
	}
	return name[:maxUploadName-len(extension)] + extension
}

// fileCap is the size welcome states. It never passes the seat budget, so a host
// with a small budget still starts and refuses what it could not keep.
func (d *daemon) fileCap() int64 {
	return min(d.fileMax, d.imageBudget)
}

// uploadFile takes one piece of a file, or drops a partial one.
func (d *daemon) uploadFile(cl *client, message frame) error {
	if d.imageRoot == "" {
		return fmt.Errorf("unknown frame type %q", message.Type)
	}
	if message.Abort {
		return d.abortUpload(cl, message)
	}
	s := cl.attached[message.Session]
	if s == nil || s.kind == kindTerminal {
		return withReason(reasonSessionUnknown, fmt.Errorf("not attached to a seat named %q", message.Session))
	}
	if err := d.fileRefusal(cl, s); err != nil {
		return err
	}
	piece, err := s.takePiece(d.imageRoot, d.imageBudget, d.fileCap(), message)
	if piece.dropped > 0 || piece.evicted > 0 {
		d.logf("%s dropped %d old files and %d unfinished uploads to stay within %d bytes", s.name, piece.evicted, piece.dropped, d.imageBudget)
	}
	if err != nil {
		return err
	}
	if piece.path != "" {
		// Size only. A name, a path or a byte never reaches a log.
		d.logf("%s took a file of %d bytes", s.name, piece.offset)
	}
	return cl.c.write(frame{Type: "file_uploaded", ID: message.ID, Session: s.name, UploadID: piece.id, Offset: piece.offset, Path: piece.path})
}

// fileRefusal is the typing guard an upload and its abort both take.
func (d *daemon) fileRefusal(cl *client, s *ptySession) error {
	if cl.owned[s.name] {
		return nil
	}
	return d.typingRefusal(cl, "a process inside a treehouse session cannot hand a seat a file, write it and name its path")
}

// abortUpload finds the upload on any seat, since an abort names no session.
func (d *daemon) abortUpload(cl *client, message frame) error {
	d.mu.Lock()
	sessions := make([]*ptySession, 0, len(d.sessions))
	for _, s := range d.sessions {
		sessions = append(sessions, s)
	}
	d.mu.Unlock()
	for _, s := range sessions {
		if !s.holdsUpload(message.UploadID) {
			continue
		}
		if err := d.fileRefusal(cl, s); err != nil {
			return err
		}
		s.imageMu.Lock()
		s.dropUploadLocked(message.UploadID)
		s.imageMu.Unlock()
		return cl.c.write(frame{Type: "file_uploaded", ID: message.ID, Session: s.name, UploadID: message.UploadID})
	}
	return withReason(reasonUploadUnknown, errors.New("no upload by that id is in progress"))
}

func (s *ptySession) holdsUpload(id string) bool {
	s.imageMu.Lock()
	defer s.imageMu.Unlock()
	return s.uploads[id] != nil
}

// pieceTaken is what one piece left behind. path is set by the last one, and
// evicted and dropped count what made room for a new upload.
type pieceTaken struct {
	id, path         string
	offset           int64
	evicted, dropped int
}

// takePiece writes one piece and renames the file into place on the last.
func (s *ptySession) takePiece(root string, budget, sizeCap int64, message frame) (pieceTaken, error) {
	s.imageMu.Lock()
	defer s.imageMu.Unlock()
	taken := pieceTaken{id: message.UploadID}
	if s.imagesClosed {
		return taken, withReason(reasonSessionUnknown, errors.New(s.name+" has ended"))
	}
	if taken.id == "" {
		if err := s.openUploadLocked(root, budget, sizeCap, message, &taken); err != nil {
			return taken, err
		}
	}
	upload := s.uploads[taken.id]
	if upload == nil {
		return taken, withReason(reasonUploadUnknown, errors.New("no upload by that id is in progress, start again"))
	}
	if message.Offset != upload.offset {
		return taken, withReason(reasonBadOffset, fmt.Errorf("the piece starts at %d and the daemon holds %d bytes", message.Offset, upload.offset))
	}
	if int64(len(message.Data)) > upload.size-upload.offset {
		s.dropUploadLocked(taken.id)
		return taken, withReason(reasonTooLarge, fmt.Errorf("the pieces pass the %d bytes declared, so the upload is dropped", upload.size))
	}
	if err := appendPiece(upload.part, message.Data); err != nil {
		s.dropUploadLocked(taken.id)
		return taken, uploadError(err)
	}
	upload.offset += int64(len(message.Data))
	upload.wrote = time.Now()
	taken.offset = upload.offset
	if upload.offset < upload.size {
		return taken, nil
	}
	if err := os.Rename(upload.part, upload.final); err != nil {
		s.dropUploadLocked(taken.id)
		return taken, uploadError(err)
	}
	delete(s.uploads, taken.id)
	taken.path = upload.final
	return taken, nil
}

// openUploadLocked reads the first piece's name and size, makes room for the whole
// file and creates the partial.
func (s *ptySession) openUploadLocked(root string, budget, sizeCap int64, message frame, taken *pieceTaken) error {
	if message.Offset != 0 {
		return withReason(reasonBadOffset, errors.New("a first piece starts at offset 0"))
	}
	if message.Size < 0 || int64(len(message.Data)) > message.Size {
		return withExit(exitUsage, errors.New("size is the whole file's length in bytes, no less than the piece"))
	}
	if message.Size > sizeCap {
		return withReason(reasonTooLarge, fmt.Errorf("the file is over %d bytes, the most one upload holds", sizeCap))
	}
	dir, err := s.uploadDir(root)
	if err != nil {
		return uploadError(err)
	}
	for len(s.uploads) >= maxOpenUploads {
		s.dropUploadLocked(s.oldestUploadLocked())
		taken.dropped++
	}
	evicted, dropped, err := s.makeRoomLocked(dir, budget, message.Size)
	taken.evicted, taken.dropped = evicted, taken.dropped+dropped
	if err != nil {
		return uploadError(err)
	}
	random := randomID(imageRandomNameBytes)
	upload := &partialUpload{
		part:  filepath.Join(dir, uploadPartPrefix+random),
		final: filepath.Join(dir, random+"-"+safeUploadName(message.Name)),
		size:  message.Size,
		wrote: time.Now(),
	}
	file, err := os.OpenFile(upload.part, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, imageFilePerm)
	if err != nil {
		return uploadError(err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(upload.part)
		return uploadError(err)
	}
	if s.uploads == nil {
		s.uploads = map[string]*partialUpload{}
	}
	taken.id = randomID(imageRandomNameBytes)
	s.uploads[taken.id] = upload
	return nil
}

// makeRoomLocked keeps the seat inside its budget with incoming more bytes on the
// way, counting what each unfinished upload declared. The oldest of either goes first.
func (s *ptySession) makeRoomLocked(dir string, budget, incoming int64) (evicted, dropped int, err error) {
	held, err := finishedFiles(dir)
	if err != nil {
		return 0, 0, err
	}
	total := incoming + s.reservedLocked()
	for _, info := range held {
		total += info.Size()
	}
	for total > budget {
		id := s.oldestUploadLocked()
		switch {
		case id != "" && (len(held) == 0 || s.uploads[id].wrote.Before(held[0].ModTime())):
			total -= s.uploads[id].size
			s.dropUploadLocked(id)
			dropped++
		case len(held) > 0:
			if err := os.Remove(filepath.Join(dir, held[0].Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return evicted, dropped, err
			}
			total -= held[0].Size()
			held = held[1:]
			evicted++
		default:
			return evicted, dropped, nil
		}
	}
	return evicted, dropped, nil
}

func (s *ptySession) reservedLocked() int64 {
	var total int64
	for _, upload := range s.uploads {
		total += upload.size
	}
	return total
}

// oldestUploadLocked is the upload written to longest ago, empty when none is open.
func (s *ptySession) oldestUploadLocked() string {
	oldest := ""
	for id, upload := range s.uploads {
		if oldest == "" || upload.wrote.Before(s.uploads[oldest].wrote) {
			oldest = id
		}
	}
	return oldest
}

func (s *ptySession) dropUploadLocked(id string) {
	if upload := s.uploads[id]; upload != nil {
		_ = os.Remove(upload.part)
		delete(s.uploads, id)
	}
}

// appendPiece adds to a partial that must already exist.
func appendPiece(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|syscall.O_NOFOLLOW, imageFilePerm)
	if err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

// uploadError strips the paths an os error carries, which hold the file's name,
// and names a full disk.
func uploadError(err error) error {
	var pathErr *fs.PathError
	var linkErr *os.LinkError
	switch {
	case errors.As(err, &pathErr):
		err = pathErr.Err
	case errors.As(err, &linkErr):
		err = linkErr.Err
	}
	wrapped := fmt.Errorf("write the file: %w", err)
	if errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT) {
		return withReason(reasonDiskFull, wrapped)
	}
	return wrapped
}

// dropPartials removes what a daemon before this one left half taken.
func dropPartials(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), uploadPartPrefix) {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
}
