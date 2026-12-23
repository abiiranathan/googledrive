package driveapi

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/abiiranathan/gdrive"
)

type uploadCall struct{ path, name, parent string }
type folderCall struct{ name, parent string }

type fakeDriveClient struct {
	existing   map[string][]gdrive.FileInfo
	listCalls  []string
	uploads    []uploadCall
	ensured    []folderCall
	listErr    error
	uploadErr  error
	folderErr  error
	folderByID map[string]string
}

func (f *fakeDriveClient) ListFilesInFolder(ctx context.Context, parent string) ([]gdrive.FileInfo, error) {
	f.listCalls = append(f.listCalls, parent)
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.existing[parent], nil
}

func (f *fakeDriveClient) UploadFile(ctx context.Context, filePath, fileName, parent string) (string, error) {
	if f.uploadErr != nil {
		return "", f.uploadErr
	}
	f.uploads = append(f.uploads, uploadCall{path: filePath, name: fileName, parent: parent})
	return "id-" + fileName, nil
}

func (f *fakeDriveClient) EnsureFolder(ctx context.Context, name, parent string) (string, error) {
	f.ensured = append(f.ensured, folderCall{name: name, parent: parent})
	if f.folderErr != nil {
		return "", f.folderErr
	}
	return "folder-" + name, nil
}

func TestSyncDirectoryUploadsOnlyMissingFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "uploads")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create uploads dir: %v", err)
	}
	for name, content := range map[string]string{
		"existing.txt": "already there",
		"missing.txt":  "new file",
		"another.txt":  "another new file",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatalf("write fixture %s: %v", name, err)
		}
	}
	fake := &fakeDriveClient{
		existing: map[string][]gdrive.FileInfo{
			"folder-uploads": {{Name: "existing.txt"}, {Name: "eclinic-20260101.dump"}},
		},
	}
	svc := &GoogleDriveService{driveClient: fake, compression: NoCompression}

	uploaded, skipped, err := svc.SyncDirectory(dir, "root")
	if err != nil {
		t.Fatalf("SyncDirectory: %v", err)
	}
	if uploaded != 2 || skipped != 1 {
		t.Fatalf("uploaded=%d skipped=%d, want 2/1", uploaded, skipped)
	}
	if len(fake.ensured) != 1 || fake.ensured[0].name != "uploads" || fake.ensured[0].parent != "root" {
		t.Fatalf("expected uploads folder under root, got %+v", fake.ensured)
	}
	if len(fake.listCalls) != 1 || fake.listCalls[0] != "folder-uploads" {
		t.Fatalf("expected one list call for uploads folder, got %v", fake.listCalls)
	}
	var names []string
	for _, upload := range fake.uploads {
		names = append(names, upload.name)
		if upload.parent != "folder-uploads" {
			t.Errorf("upload parent = %q, want uploads folder", upload.parent)
		}
	}
	sort.Strings(names)
	if len(names) != 2 || names[0] != "another.txt" || names[1] != "missing.txt" {
		t.Fatalf("uploaded names = %v, want [another.txt missing.txt]", names)
	}
}

func TestSyncDirectorySingleFileAndDefaultsToRoot(t *testing.T) {
	file := filepath.Join(t.TempDir(), "scan.png")
	if err := os.WriteFile(file, []byte("png-bytes"), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	fake := &fakeDriveClient{}
	svc := &GoogleDriveService{driveClient: fake, compression: NoCompression}

	uploaded, skipped, err := svc.SyncDirectory(file, "")
	if err != nil {
		t.Fatalf("SyncDirectory: %v", err)
	}
	if uploaded != 1 || skipped != 0 {
		t.Fatalf("uploaded=%d skipped=%d, want 1/0", uploaded, skipped)
	}
	if len(fake.listCalls) != 1 || fake.listCalls[0] != "root" {
		t.Fatalf("expected list of root, got %v", fake.listCalls)
	}
	if len(fake.uploads) != 1 || fake.uploads[0].name != "scan.png" || fake.uploads[0].parent != "root" {
		t.Fatalf("unexpected uploads: %+v", fake.uploads)
	}
}

func TestSyncDirectoryRejectsCompressionAndPropagatesErrors(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(file, []byte("a"), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	if _, _, err := (&GoogleDriveService{compression: GZipCompression}).SyncDirectory(dir, "root"); err == nil {
		t.Fatal("expected compression rejection")
	}
	listErr := errors.New("list failed")
	if _, _, err := (&GoogleDriveService{driveClient: &fakeDriveClient{listErr: listErr}, compression: NoCompression}).SyncDirectory(dir, "root"); !errors.Is(err, listErr) {
		t.Fatalf("expected list error, got %v", err)
	}
	uploadErr := errors.New("upload failed")
	if _, _, err := (&GoogleDriveService{driveClient: &fakeDriveClient{uploadErr: uploadErr}, compression: NoCompression}).SyncDirectory(dir, "root"); !errors.Is(err, uploadErr) {
		t.Fatalf("expected upload error, got %v", err)
	}
}
