package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/fsutil"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod-core/transfer"
)

const filesPrefix = "/v1/files/"

func filePathFromRequest(r *http.Request) string {
	return strings.TrimPrefix(r.URL.Path, filesPrefix)
}

func agentFileScope(workdir string) fsutil.PathScope {
	if strings.TrimSpace(workdir) == "" {
		return fsutil.DefaultScope(paths.ProgramDataAgent)
	}
	return fsutil.DefaultScope(workdir)
}

func HandlePutFile(workdir string, w http.ResponseWriter, r *http.Request) {
	rel := filePathFromRequest(r)
	abs, err := agentFileScope(workdir).Resolve(rel)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	wantSHA := transfer.NormalizeSHA(r.Header.Get(transfer.HeaderSHA256))
	// Unique temp name avoids colliding with a prior PUT's locked *.tmp.
	f, err := os.CreateTemp(filepath.Dir(abs), filepath.Base(abs)+".*.tmp")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	tmp := f.Name()
	h := sha256.New()
	written, err := io.Copy(io.MultiWriter(f, h), r.Body)
	if err != nil {
		f.Close()
		os.Remove(tmp)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if r.ContentLength > 0 && written != r.ContentLength {
		os.Remove(tmp)
		writeError(w, http.StatusBadRequest, transfer.WrapEOF("put", "", abs, 1, written, r.ContentLength, io.ErrUnexpectedEOF).Error())
		return
	}
	gotSHA := hex.EncodeToString(h.Sum(nil))
	if wantSHA != "" && gotSHA != wantSHA {
		os.Remove(tmp)
		writeError(w, http.StatusBadRequest, transfer.WrapChecksum("put", "", abs, 1, gotSHA, wantSHA, written, r.ContentLength).Error())
		return
	}
	if err := replaceFile(tmp, abs); err != nil {
		os.Remove(tmp)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set(transfer.HeaderSHA256, gotSHA)
	w.Header().Set("Content-Length", "0")
	w.WriteHeader(http.StatusNoContent)
}

// replaceFile moves tmp onto abs. Windows cannot os.Rename over an existing file and
// Defender/installers often lock just-written .exe names, so we remove+rename then
// fall back to truncate-copy, with short retries on sharing violations.
func replaceFile(tmp, abs string) error {
	var last error
	for attempt := 0; attempt < 5; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 250 * time.Millisecond)
		}
		_ = os.Remove(abs)
		if err := os.Rename(tmp, abs); err == nil {
			return nil
		} else {
			last = err
		}
		in, err := os.Open(tmp)
		if err != nil {
			return err
		}
		out, err := os.OpenFile(abs, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			in.Close()
			last = err
			if fileBusy(err) {
				continue
			}
			return err
		}
		_, copyErr := io.Copy(out, in)
		closeErr := out.Close()
		in.Close()
		if copyErr != nil {
			last = copyErr
			if fileBusy(copyErr) {
				continue
			}
			return copyErr
		}
		if closeErr != nil {
			last = closeErr
			if fileBusy(closeErr) {
				continue
			}
			return closeErr
		}
		return nil
	}
	return last
}

func fileBusy(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "being used by another process") ||
		strings.Contains(s, "access is denied")
}

func HandleGetFile(workdir string, w http.ResponseWriter, r *http.Request) {
	rel := filePathFromRequest(r)
	abs, err := agentFileScope(workdir).Resolve(rel)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	st, err := os.Stat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	digest, err := transfer.DigestFile(abs)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	f, err := os.Open(abs)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	w.Header().Set(transfer.HeaderSHA256, digest)
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, f)
}

func HandleDeleteFile(workdir string, w http.ResponseWriter, r *http.Request) {
	rel := filePathFromRequest(r)
	abs, err := agentFileScope(workdir).Resolve(rel)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := os.Remove(abs); err != nil {
		if os.IsNotExist(err) {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
