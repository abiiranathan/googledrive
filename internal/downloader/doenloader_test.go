package downloader_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abiiranathan/googledrive/internal/downloader"
)

// ── Mock ───────────────────────────────────────────────────────────────────────

type mockDrive struct {
	bytesWritten int64
	err          error
	calledWith   struct{ fileID, outputPath string }
}

func (m *mockDrive) DownloadFile(_ context.Context, fileID, outputPath string) (int64, error) {
	m.calledWith.fileID = fileID
	m.calledWith.outputPath = outputPath
	return m.bytesWritten, m.err
}

// ── Tests ──────────────────────────────────────────────────────────────────────

func TestDownload_Success(t *testing.T) {
	mock := &mockDrive{bytesWritten: 1024}
	dl := downloader.New(mock)

	if err := dl.Download(context.Background(), "file-abc", "/tmp/out.pdf"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if mock.calledWith.fileID != "file-abc" {
		t.Errorf("fileID: got %q, want %q", mock.calledWith.fileID, "file-abc")
	}
	if mock.calledWith.outputPath != "/tmp/out.pdf" {
		t.Errorf("outputPath: got %q, want %q", mock.calledWith.outputPath, "/tmp/out.pdf")
	}
}

func TestDownload_DriveError_Propagates(t *testing.T) {
	driveErr := errors.New("network timeout")
	mock := &mockDrive{err: driveErr}
	dl := downloader.New(mock)

	err := dl.Download(context.Background(), "file-abc", "/tmp/out.pdf")
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !errors.Is(err, driveErr) {
		t.Errorf("expected wrapped drive error, got: %v", err)
	}
}
