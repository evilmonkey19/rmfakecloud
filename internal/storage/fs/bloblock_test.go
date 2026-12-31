package fs

import (
	"path"
	"testing"
	"time"

	"github.com/danjacques/gofslock/fslock"
)

func TestRootReadWaitsForWriterLock(t *testing.T) {
	fs, uid := newNotebookTestStorage(t)
	historyPath := path.Join(fs.getUserBlobPath(uid), historyFile)
	held, err := fslock.Lock(historyPath)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, _, _, _, err := fs.LoadBlob(uid, rootBlob)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("root read returned while writer held lock: %v", err)
	case <-time.After(40 * time.Millisecond):
	}
	if err := held.Unlock(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("root read failed after lock release: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("root read did not finish after lock release")
	}
}
