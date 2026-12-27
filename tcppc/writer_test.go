package tcppc

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestRotWriterFindFileName(t *testing.T) {
	// The date differs between the time zones at this time.
	ts := time.Date(2024, 1, 1, 23, 30, 5, 0, time.UTC).Unix()

	for _, tt := range []struct {
		format string
		loc    *time.Location
		want   string
	}{
		{"session.jsonl", time.UTC, "session.jsonl"},
		{"%Y%m%d/%H%M%S.jsonl", time.UTC, "20240101/233005.jsonl"},
		{"%Y%m%d/%H%M%S.jsonl", time.FixedZone("JST", 9*60*60), "20240102/083005.jsonl"},
	} {
		w := &RotWriter{FileNameFmt: tt.format, Location: tt.loc}
		if got := w.findFileName(ts); got != tt.want {
			t.Errorf("findFileName() with %q in %s = %q, want %q", tt.format, tt.loc, got, tt.want)
		}
	}
}

func TestRotWriterCreatesDirectories(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a", "b", "session.jsonl")
	w := &RotWriter{FileNameFmt: path, Location: time.UTC}
	w.update()
	defer func() { _ = w.Close() }()

	if !fileExists(path) {
		t.Errorf("%s was not created", path)
	}
}

func TestRotWriterAppendsToExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.jsonl")
	if err := os.WriteFile(path, []byte("old\n"), 0644); err != nil {
		t.Fatal(err)
	}

	w := &RotWriter{FileNameFmt: path, Location: time.UTC}
	w.update()
	defer func() { _ = w.Close() }()

	if _, err := w.Write([]byte("new")); err != nil {
		t.Fatal(err)
	}
	if got := string(readFile(t, path)); got != "old\nnew\n" {
		t.Errorf("got %q", got)
	}
}

func TestRotWriterWrite(t *testing.T) {
	w, path := newTestWriter(t)

	// data has spare capacity, so appending to it would overwrite buf.
	buf := []byte("hello world")
	data := buf[:5]

	n, err := w.Write(data)
	if n != len(data) || err != nil {
		t.Errorf("Write() = %d, %v, want %d, nil", n, err, len(data))
	}
	if string(buf) != "hello world" {
		t.Errorf("the caller's buffer was modified: %q", buf)
	}
	if got := string(readFile(t, path)); got != "hello\n" {
		t.Errorf("got %q", got)
	}
}

func TestRotWriterConcurrentWrite(t *testing.T) {
	w, path := newTestWriter(t)

	const n = 100
	var want []string
	var wg sync.WaitGroup
	for i := range n {
		line := fmt.Sprintf("line-%03d", i)
		want = append(want, line)
		wg.Go(func() {
			if _, err := w.Write([]byte(line)); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()

	got := strings.Fields(string(readFile(t, path)))
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("lines were lost or mixed: %q", got)
	}
}

func TestRotWriterWriteAfterClose(t *testing.T) {
	w, _ := newTestWriter(t)

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("data")); err == nil {
		t.Error("Write() after Close() succeeded")
	}
	if err := w.WriteSession(NewSession(&Flow{})); err == nil {
		t.Error("WriteSession() after Close() succeeded")
	}
}

// A session may arrive before the rotation goroutine runs for the first time.
func TestNewWriterOpensFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.jsonl")
	w := NewWriter(path, 0, 0, time.UTC)

	if _, err := w.Write([]byte("data")); err != nil {
		t.Error(err)
	}
	if err := w.Close(); err != nil {
		t.Error(err)
	}
	if got := string(readFile(t, path)); got != "data\n" {
		t.Errorf("got %q", got)
	}
}

// The process may be suspended or delayed at the exact time of rotation.
func TestRotWriterRotatesAfterMissedTime(t *testing.T) {
	dir := t.TempDir()

	synctest.Test(t, func(t *testing.T) {
		w := &RotWriter{FileNameFmt: filepath.Join(dir, "%H%M%S"), RotInt: 10, Location: time.UTC}
		w.update()
		time.Sleep(15 * time.Second)
		w.update()
		if err := w.Close(); err != nil {
			t.Error(err)
		}
	})

	if !fileExists(filepath.Join(dir, "000015")) {
		t.Error("the file was not rotated")
	}
}

func TestRotWriterRotation(t *testing.T) {
	for _, tt := range []struct {
		name              string
		rotInt, rotOffset int
		want              map[string]string
	}{
		{"disabled", 0, 0, map[string]string{
			"000000": "1\n6\n11\n16\n21\n",
		}},
		{"without offset", 10, 0, map[string]string{
			"000000": "1\n6\n", "000010": "11\n16\n", "000020": "21\n",
		}},
		{"with offset", 10, 3, map[string]string{
			"000000": "1\n", "000003": "6\n11\n", "000013": "16\n21\n", "000023": "",
		}},
		{"offset larger than interval", 10, 13, map[string]string{
			"000000": "1\n", "000003": "6\n11\n", "000013": "16\n21\n", "000023": "",
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()

			// The fake clock starts at midnight UTC on 2000-01-01.
			synctest.Test(t, func(t *testing.T) {
				w := NewWriter(filepath.Join(dir, "%H%M%S"), tt.rotInt, tt.rotOffset, time.UTC)

				// Write one second off the rotation times to keep the order of
				// writes and rotations deterministic.
				time.Sleep(time.Second)
				for i := range 5 {
					if _, err := fmt.Fprint(w, i*5+1); err != nil {
						t.Error(err)
					}
					time.Sleep(5 * time.Second)
				}

				if err := w.Close(); err != nil {
					t.Error(err)
				}
				// Let the update goroutine notice the close and exit.
				time.Sleep(time.Second)
			})

			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != len(tt.want) {
				t.Errorf("got %d files, want %d: %v", len(entries), len(tt.want), entries)
			}
			for name, want := range tt.want {
				if got := string(readFile(t, filepath.Join(dir, name))); got != want {
					t.Errorf("%s: got %q, want %q", name, got, want)
				}
			}
		})
	}
}
