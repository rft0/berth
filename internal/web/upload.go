package web

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"berth/internal/proto"
	"berth/internal/store"
)

// uploadLifetime is how long an upload may wait for its next part or for the
// deployment it belongs to.
const uploadLifetime = time.Hour

var uploadID = regexp.MustCompile(`^[A-Z2-7]{26}$`) // what rand.Text returns

// uploadPath is where an upload waits for its deployment, or "" if the id is not
// valid. Everybody can reach only their own uploads.
func (s *server) uploadPath(account *store.Account, id string) string {
	if !uploadID.MatchString(id) {
		return ""
	}
	return filepath.Join(s.uploads, strconv.FormatInt(account.ID, 10)+"-"+id)
}

// upload stores one part of a file at ?offset=. Parts come in order, because
// proxies limit how much one request may carry. Sending a part again is
// harmless, so the client can repeat one whose answer got lost.
func (s *server) upload(w http.ResponseWriter, r *http.Request) {
	account := s.allowed(w, r)
	if account == nil {
		return
	}
	path := s.uploadPath(account, r.PathValue("id"))
	offset, err := strconv.ParseInt(r.FormValue("offset"), 10, 64)
	if path == "" || err != nil || offset < 0 {
		fail(w, http.StatusBadRequest, "The request is not valid.")
		return
	}
	var tooLarge *http.MaxBytesError
	switch err := writePart(path, offset, r.Body); {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, errGap):
		fail(w, http.StatusConflict, "The server no longer has the start of this upload. Try again.")
	case errors.As(err, &tooLarge):
		fail(w, http.StatusRequestEntityTooLarge, "This part of the upload is too large.")
	default:
		log.Printf("upload: %v", err)
		fail(w, http.StatusInternalServerError, "The server could not store the upload: "+err.Error())
	}
}

var errGap = errors.New("a part is missing")

func writePart(path string, offset int64, r io.Reader) error {
	flags := os.O_WRONLY
	if offset == 0 {
		flags |= os.O_CREATE
		// Images hold the code of an app, so only root may look.
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(path, flags, 0o600)
	if errors.Is(err, os.ErrNotExist) {
		return errGap
	}
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err == nil && info.Size() < offset {
		err = errGap
	}
	if err == nil {
		_, err = io.Copy(io.NewOffsetWriter(f, offset), r)
	}
	return errors.Join(err, f.Close())
}

// sweep deletes uploads that nobody finished.
func (s *server) sweep(ctx context.Context) {
	for {
		files, _ := os.ReadDir(s.uploads)
		for _, e := range files {
			if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > uploadLifetime {
				os.Remove(filepath.Join(s.uploads, e.Name()))
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(uploadLifetime):
		}
	}
}

// heartbeat sends an empty frame now and then until stop is called. Proxies
// close a connection that stays silent, and a slow start of an app does.
func heartbeat(out io.Writer, every time.Duration) (stop func()) {
	quit, ended := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-quit:
				return
			case <-t.C:
				io.WriteString(out, proto.Heartbeat)
			}
		}
	}()
	return func() {
		close(quit)
		<-ended
	}
}
