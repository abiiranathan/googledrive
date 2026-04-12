// Package downloader provides functionality for downloading files from Google
// Drive to the local filesystem.
//
// Dependencies are injected through the DriveDownloader interface, keeping this
// package decoupled from any specific Google Drive client implementation and
// making it straightforward to unit-test with a mock.
package downloader

import (
	"context"
	"fmt"
)

// DriveDownloader is the interface that wraps the single Google Drive download
// operation required by this package.
//
// The gdrive.DriveClient type satisfies this interface.
type DriveDownloader interface {
	// DownloadFile fetches the Drive file identified by fileID and writes it to
	// outputPath. It returns the number of bytes written.
	DownloadFile(ctx context.Context, fileID, outputPath string) (int64, error)
}

// Downloader fetches files from Google Drive and saves them locally.
type Downloader struct {
	drive DriveDownloader
}

// New returns a Downloader that delegates Drive operations to drive.
func New(drive DriveDownloader) *Downloader {
	return &Downloader{drive: drive}
}

// Download retrieves the Drive file identified by fileID and writes it to
// outputPath. It reports the number of bytes written on success.
func (d *Downloader) Download(ctx context.Context, fileID, outputPath string) error {
	n, err := d.drive.DownloadFile(ctx, fileID, outputPath)
	if err != nil {
		return fmt.Errorf("downloading file %q to %q: %w", fileID, outputPath, err)
	}
	fmt.Printf("Downloaded %d bytes → %s\n", n, outputPath)
	return nil
}
