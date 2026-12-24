package elevate

import (
	"bytes"
	"io"
	"os"
	"strings"
)

// logTailer incrementally reads a log file that another process appends to.
// It remembers the byte offset and any partial line between polls.
type logTailer struct {
	path    string
	onLine  func(string)
	offset  int64
	pending []byte
	bomDone bool
}

// poll reads bytes appended since the previous poll, strips a leading UTF-8
// BOM once, and forwards every complete line. A missing log file is normal
// while the elevated helper is still starting.
func (t *logTailer) poll() error {
	f, err := os.Open(t.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer func() { _ = f.Close() }()

	if _, err := f.Seek(t.offset, io.SeekStart); err != nil {
		return err
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}

	t.offset += int64(len(data))
	t.pending = append(t.pending, data...)
	t.stripBOM()
	t.emitComplete()

	return nil
}

// flush forwards a trailing partial line once the helper has exited.
func (t *logTailer) flush() {
	if len(t.pending) == 0 {
		return
	}
	line := strings.TrimRight(string(t.pending), "\r\n")
	t.pending = nil
	if line != "" && t.onLine != nil {
		t.onLine(line)
	}
}

func (t *logTailer) stripBOM() {
	if t.bomDone || len(t.pending) == 0 {
		return
	}
	t.bomDone = true
	t.pending = bytes.TrimPrefix(t.pending, []byte{0xEF, 0xBB, 0xBF})
}

func (t *logTailer) emitComplete() {
	for {
		i := bytes.IndexByte(t.pending, '\n')
		if i < 0 {
			return
		}
		line := strings.TrimSuffix(string(t.pending[:i]), "\r")
		t.pending = t.pending[i+1:]
		if line != "" && t.onLine != nil {
			t.onLine(line)
		}
	}
}
