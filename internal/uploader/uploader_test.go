package uploader_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/abiiranathan/googledrive/internal/uploader"
	"google.golang.org/api/drive/v3"
)

// ── Mocks ──────────────────────────────────────────────────────────────────────

// mockDrive records every call made to it so tests can assert on behaviour.
type mockDrive struct {
	uploadedFiles []fileCall
	uploadedDirs  []dirCall
	syncedDirs    []dirCall
	fileErr       error
	dirErr        error
	syncUploaded  int
	syncSkipped   int
	syncErr       error
}

type fileCall struct{ path, parentID string }
type dirCall struct{ path, parentID string }

func (m *mockDrive) UploadFile(localPath string, fi os.FileInfo, parentID string) (*drive.File, error) {
	m.uploadedFiles = append(m.uploadedFiles, fileCall{localPath, parentID})
	return nil, m.fileErr
}

func (m *mockDrive) UploadDirectory(localPath, parentID string) ([]*drive.File, error) {
	m.uploadedDirs = append(m.uploadedDirs, dirCall{localPath, parentID})
	return nil, m.dirErr
}

func (m *mockDrive) SyncDirectory(localPath, parentID string) (int, int, error) {
	m.syncedDirs = append(m.syncedDirs, dirCall{localPath, parentID})
	return m.syncUploaded, m.syncSkipped, m.syncErr
}

// ── Helpers ────────────────────────────────────────────────────────────────────

// tempFile creates a real temporary file and returns its path. The file is
// automatically removed when the test ends.
func tempFile(t *testing.T) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "upload-*.txt")
	if err != nil {
		t.Fatalf("creating temp file: %v", err)
	}
	f.Close()
	return f.Name()
}

// tempDir creates a real temporary directory and returns its path.
func tempDir(t *testing.T) string {
	t.Helper()
	return t.TempDir()
}

// ── Tests ──────────────────────────────────────────────────────────────────────

func TestUpload_SingleFile(t *testing.T) {
	path := tempFile(t)
	mock := &mockDrive{}
	ul := uploader.New(mock)

	if err := ul.Upload("parent-123", path); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(mock.uploadedFiles) != 1 {
		t.Fatalf("expected 1 file upload, got %d", len(mock.uploadedFiles))
	}
	if mock.uploadedFiles[0].path != path {
		t.Errorf("path: got %q, want %q", mock.uploadedFiles[0].path, path)
	}
	if mock.uploadedFiles[0].parentID != "parent-123" {
		t.Errorf("parentID: got %q, want %q", mock.uploadedFiles[0].parentID, "parent-123")
	}
}

func TestUpload_Directory(t *testing.T) {
	dir := tempDir(t)
	mock := &mockDrive{}
	ul := uploader.New(mock)

	if err := ul.Upload("parent-abc", dir); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(mock.uploadedDirs) != 1 {
		t.Fatalf("expected 1 dir upload, got %d", len(mock.uploadedDirs))
	}
	if mock.uploadedDirs[0].path != dir {
		t.Errorf("dir path: got %q, want %q", mock.uploadedDirs[0].path, dir)
	}
}

func TestUpload_MultiplePaths(t *testing.T) {
	f1 := tempFile(t)
	f2 := tempFile(t)
	dir := tempDir(t)
	mock := &mockDrive{}
	ul := uploader.New(mock)

	if err := ul.Upload("parent-xyz", f1, f2, dir); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(mock.uploadedFiles) != 2 {
		t.Errorf("expected 2 file uploads, got %d", len(mock.uploadedFiles))
	}
	if len(mock.uploadedDirs) != 1 {
		t.Errorf("expected 1 dir upload, got %d", len(mock.uploadedDirs))
	}
}

func TestUpload_DefaultsToRoot_WhenParentIDEmpty(t *testing.T) {
	path := tempFile(t)
	mock := &mockDrive{}
	ul := uploader.New(mock)

	if err := ul.Upload("", path); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if mock.uploadedFiles[0].parentID != "root" {
		t.Errorf("expected parentID %q, got %q", "root", mock.uploadedFiles[0].parentID)
	}
}

func TestUpload_ExplicitRootParent(t *testing.T) {
	path := tempFile(t)
	mock := &mockDrive{}
	ul := uploader.New(mock)

	if err := ul.Upload("root", path); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if mock.uploadedFiles[0].parentID != "root" {
		t.Errorf("expected parentID %q, got %q", "root", mock.uploadedFiles[0].parentID)
	}
}

func TestUpload_NonExistentPath(t *testing.T) {
	mock := &mockDrive{}
	ul := uploader.New(mock)

	err := ul.Upload("parent-123", filepath.Join(t.TempDir(), "does-not-exist.txt"))
	if err == nil {
		t.Fatal("expected an error for non-existent path, got nil")
	}
}

func TestUpload_DriveFileError_Propagates(t *testing.T) {
	path := tempFile(t)
	mock := &mockDrive{fileErr: errors.New("quota exceeded")}
	ul := uploader.New(mock)

	err := ul.Upload("parent-123", path)
	if err == nil {
		t.Fatal("expected error from drive, got nil")
	}
	if !errors.Is(err, mock.fileErr) {
		t.Errorf("expected wrapped quota error, got: %v", err)
	}
}

func TestUpload_DriveDirError_Propagates(t *testing.T) {
	dir := tempDir(t)
	mock := &mockDrive{dirErr: errors.New("permission denied")}
	ul := uploader.New(mock)

	err := ul.Upload("parent-123", dir)
	if err == nil {
		t.Fatal("expected error from drive, got nil")
	}
	if !errors.Is(err, mock.dirErr) {
		t.Errorf("expected wrapped permission error, got: %v", err)
	}
}

func TestSync_CallsSyncDirectory(t *testing.T) {
	dir1 := tempDir(t)
	dir2 := tempDir(t)
	mock := &mockDrive{syncUploaded: 2, syncSkipped: 3}
	ul := uploader.New(mock)

	if err := ul.Sync("parent-sync", dir1, dir2); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(mock.syncedDirs) != 2 {
		t.Fatalf("expected 2 sync calls, got %d", len(mock.syncedDirs))
	}
	if mock.syncedDirs[0].parentID != "parent-sync" {
		t.Errorf("parentID: got %q, want parent-sync", mock.syncedDirs[0].parentID)
	}
}

func TestSync_DefaultsToRoot(t *testing.T) {
	dir := tempDir(t)
	mock := &mockDrive{}
	ul := uploader.New(mock)

	if err := ul.Sync("", dir); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if mock.syncedDirs[0].parentID != "root" {
		t.Errorf("expected root parent, got %q", mock.syncedDirs[0].parentID)
	}
}

func TestSync_ErrorPropagates(t *testing.T) {
	dir := tempDir(t)
	mock := &mockDrive{syncErr: errors.New("drive unavailable")}
	ul := uploader.New(mock)

	err := ul.Sync("parent", dir)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, mock.syncErr) {
		t.Errorf("expected wrapped sync error, got: %v", err)
	}
}
