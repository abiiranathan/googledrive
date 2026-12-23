// Package uploader provides functionality for uploading local files and
// directories to Google Drive.
//
// Dependencies are injected through the DriveUploader interface, keeping this
// package decoupled from any specific Google Drive client implementation and
// making it straightforward to unit-test with a mock.
package uploader

import (
	"fmt"
	"os"

	"google.golang.org/api/drive/v3"
)

// DriveUploader is the interface that wraps the two Google Drive upload
// operations required by this package.
//
// Implementations must be safe for sequential calls. The driveapi.GoogleDriveService
// type satisfies this interface.
type DriveUploader interface {
	// UploadFile uploads a single file to the Drive folder identified by parentID.
	// fi must describe the file at localPath. It returns the created Drive file metadata.
	UploadFile(localPath string, fi os.FileInfo, parentID string) (*drive.File, error)

	// UploadDirectory recursively uploads a local directory tree to the Drive
	// folder identified by parentID, preserving the directory structure.
	// It returns the metadata of every Drive file created during the upload.
	UploadDirectory(localPath string, parentID string) ([]*drive.File, error)

	// SyncDirectory uploads only files missing from parentID, placing directory
	// contents directly inside parentID and returning uploaded/skipped counts.
	SyncDirectory(localPath string, parentID string) (uploaded, skipped int, err error)
}

// Uploader orchestrates uploading one or more local paths to Google Drive.
type Uploader struct {
	drive DriveUploader
}

// New returns an Uploader that delegates Drive operations to drive.
func New(drive DriveUploader) *Uploader {
	return &Uploader{drive: drive}
}

// Upload sends each path in localPaths to the Drive folder identified by
// parentID. When parentID is empty or equal to "root", files land in the
// authenticated user's root My Drive folder.
//
// Files and directories are handled transparently: directories are uploaded
// recursively, preserving the local folder structure inside Drive.
//
// Upload returns on the first error encountered; previously uploaded paths are
// not rolled back.
func (u *Uploader) Upload(parentID string, localPaths ...string) error {
	if parentID == "" {
		parentID = "root"
	}

	for _, localPath := range localPaths {
		if err := u.uploadPath(localPath, parentID); err != nil {
			return err
		}
	}
	return nil
}

// uploadPath stats localPath and delegates to the appropriate DriveUploader
// method depending on whether it is a regular file or a directory.
// Sync uploads only files from localPaths that do not already exist in the
// destination Drive folder. A local directory is mapped to a Drive folder
// named after it on disk under parentID, preserving any relative
// subdirectories.
//
// Existing files are listed once per destination folder and skipped without
// uploading again. Sync returns on the first error encountered.
func (u *Uploader) Sync(parentID string, localPaths ...string) error {
	if parentID == "" {
		parentID = "root"
	}
	totalUploaded, totalSkipped := 0, 0
	for _, localPath := range localPaths {
		uploaded, skipped, err := u.drive.SyncDirectory(localPath, parentID)
		if err != nil {
			return fmt.Errorf("syncing %q: %w", localPath, err)
		}
		totalUploaded += uploaded
		totalSkipped += skipped
	}
	fmt.Printf("Sync complete: %d uploaded, %d skipped (already existing)\n",
		totalUploaded, totalSkipped)
	return nil
}

func (u *Uploader) uploadPath(localPath, parentID string) error {
	fi, err := os.Stat(localPath)
	if err != nil {
		return fmt.Errorf("cannot access %q: %w", localPath, err)
	}

	if fi.IsDir() {
		if _, err := u.drive.UploadDirectory(localPath, parentID); err != nil {
			return fmt.Errorf("uploading directory %q: %w", localPath, err)
		}
		return nil
	}

	if _, err := u.drive.UploadFile(localPath, fi, parentID); err != nil {
		return fmt.Errorf("uploading file %q: %w", localPath, err)
	}
	return nil
}
