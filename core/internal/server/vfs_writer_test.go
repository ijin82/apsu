package server

import (
	"errors"
	"strings"
	"testing"

	"golang.org/x/net/webdav"
)

type failingWebDAVFile struct {
	webdav.File
}

func (f *failingWebDAVFile) Write(p []byte) (int, error) {
	return 0, errors.New("write failed")
}

func (f *failingWebDAVFile) Close() error {
	return nil
}

func TestBufferedFileWriterReportsFlushFailure(t *testing.T) {
	writer := newBufferedFileWriter(&failingWebDAVFile{}, 8)
	if _, err := writer.Write([]byte("1234")); err != nil {
		t.Fatalf("buffered Write() failed early: %v", err)
	}
	err := writer.Close()
	if err == nil || !strings.Contains(err.Error(), "write failed") {
		t.Fatalf("Close() error = %v, want flush failure", err)
	}

	writer = newBufferedFileWriter(&failingWebDAVFile{}, 8)
	if _, err := writer.Write([]byte("1234")); err != nil {
		t.Fatalf("buffered Write() failed early: %v", err)
	}
	if _, err := writer.Seek(0, 0); err == nil || !strings.Contains(err.Error(), "write failed") {
		t.Fatalf("Seek() error = %v, want flush failure", err)
	}
}
