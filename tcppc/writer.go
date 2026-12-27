package tcppc

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/jehiah/go-strftime"
)

func fileExists(filename string) bool {
	_, err := os.Stat(filename)
	return err == nil
}

type RotWriter struct {
	// Filename format w/ time indicators of strftime.
	FileNameFmt string
	// Rotation interval in second.
	RotInt int64
	// Rotation interval offset in second.
	RotOffset int64
	// Location used as timezone in FileNameFmt.
	Location *time.Location
	// Current file object.
	file *os.File
	// Last rotation time.
	lstRotTime int64
	// True if this writer is closed.
	// This flag is used to make the update goroutine exit.
	closed bool
	// Number of session data written to file.
	numSessions int
	// Mutex object for exclusive control of writing data to file.
	mutex sync.RWMutex
}

func NewWriter(fileNameFmt string, rotInt, rotOffset int, loc *time.Location) *RotWriter {
	w := &RotWriter{
		FileNameFmt: fileNameFmt,
		RotInt:      int64(rotInt),
		RotOffset:   int64(rotOffset),
		Location:    loc,
		file:        nil,
		lstRotTime:  0,
		closed:      false,
	}

	// Open the first file before returning because Write fails without it.
	w.update()

	go func() {
		for {
			time.Sleep(100 * time.Millisecond)
			if !w.update() {
				return
			}
		}
	}()

	return w
}

func (w *RotWriter) findFileName(ts int64) string {
	// Convert unix time to native time.
	tmpTime := time.Unix(ts, 0).In(w.Location)

	// Fill format of date and time in FileNameFmt.
	fileNameFmt := w.FileNameFmt
	fileName := strftime.Format(fileNameFmt, tmpTime)

	return fileName
}

// needsRotation compares rotation periods instead of checking for the exact
// second of rotation, which may pass without a call to update.
func (w *RotWriter) needsRotation(curTime int64) bool {
	if w.RotInt <= 0 {
		return false
	}
	return (curTime-w.RotOffset)/w.RotInt > (w.lstRotTime-w.RotOffset)/w.RotInt
}

// update opens or rotates the file if necessary. It returns false if the writer
// is closed.
func (w *RotWriter) update() bool {
	w.mutex.Lock()
	defer w.mutex.Unlock()

	if w.closed {
		return false
	}

	curTime := time.Now().Unix()

	if w.needsRotation(curTime) {
		if w.file != nil {
			if err := w.file.Close(); err != nil {
				log.Printf("Failed to close the session file: %s\n", err)
			}
			w.file = nil

			log.Printf("Wrote %d session data.\n", w.numSessions)
		}
	}

	if w.file == nil {
		fileName := w.findFileName(curTime)
		dirName := filepath.Dir(fileName)

		// Create directories if not exists.
		if !fileExists(dirName) {
			err := os.MkdirAll(dirName, 0755)
			if err == nil {
				log.Printf("Create directories: %s\n", dirName)
			} else {
				log.Fatalf("Failed to create directories: %s (%s)", dirName, err)
			}
		}

		file, err := os.OpenFile(fileName, os.O_RDWR|os.O_CREATE|os.O_APPEND, 0644)
		if err == nil {
			log.Printf("Created a session file: %s\n", fileName)
		} else {
			log.Fatalf("Failed to create a session file: %s (%s)\n", fileName, err)
		}

		w.lstRotTime = curTime
		w.numSessions = 0
		w.file = file
	}

	return true
}

func (w *RotWriter) Write(data []byte) (n int, err error) {
	w.mutex.Lock()
	defer w.mutex.Unlock()

	w.numSessions += 1

	// Copy into a new buffer because appending '\n' to data directly may
	// overwrite the caller's backing array. A single write also keeps the
	// line and its newline together.
	line := make([]byte, len(data)+1)
	copy(line, data)
	line[len(data)] = '\n'

	n, err = w.file.Write(line)

	// io.Writer requires n <= len(data), so do not count the added newline.
	return min(n, len(data)), err
}

// WriteSession writes the session as a line of JSON.
func (w *RotWriter) WriteSession(session *Session) error {
	outputJson, err := json.Marshal(session)
	if err != nil {
		return fmt.Errorf("failed to encode the session: %w", err)
	}

	_, err = w.Write(outputJson)
	return err
}

func (w *RotWriter) Close() error {
	w.mutex.Lock()
	defer w.mutex.Unlock()

	w.closed = true

	return w.file.Close()
}
