package driveapi

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/abiiranathan/gdrive"
	"github.com/abiiranathan/googledrive/files"
	"google.golang.org/api/drive/v3"
	"google.golang.org/api/option"
)

type Compression int

const (
	NoCompression               = -1
	GZipCompression Compression = iota
	ZipCompression
)

const driveRootID = "root"

// DriveFileClient is the subset of gdrive.DriveClient used by SyncDirectory,
// plus folder lookup/creation. It is an interface so sync logic can be
// unit-tested without network calls.
type DriveFileClient interface {
	ListFilesInFolder(ctx context.Context, parentFolderID string) ([]gdrive.FileInfo, error)
	UploadFile(ctx context.Context, filePath, fileName, parentFolderID string) (string, error)
	EnsureFolder(ctx context.Context, name, parentFolderID string) (string, error)
}

// driveFileClient adapts gdrive.DriveClient and the existing folder helper to
// the DriveFileClient interface.
type driveFileClient struct {
	*gdrive.DriveClient
	service *drive.Service
}

func (c *driveFileClient) EnsureFolder(
	ctx context.Context, name string, parentFolderID string) (string, error) {
	dir, err := GetOrCreateDirectory(ctx, c.service, name, parentFolderID)
	if err != nil {
		return "", err
	}
	return dir.Id, nil
}

type GoogleDriveService struct {
	service     *drive.Service
	driveClient DriveFileClient
	compression Compression
}

// NewGoogleDriveService initializes a new GoogleDriveService.
// If compression is provided, every file is compressed before being sent.
func NewGoogleDriveService(client *http.Client, compression ...Compression) (*GoogleDriveService, error) {
	service, err := drive.NewService(context.Background(), option.WithHTTPClient(client))
	if err != nil {
		return nil, fmt.Errorf("failed to create Drive API client: %v", err)
	}
	gdriveClient, err := gdrive.NewDriveClient(context.Background(), client)
	if err != nil {
		return nil, fmt.Errorf("failed to create gdrive client: %v", err)
	}

	svc := &GoogleDriveService{
		service:     service,
		driveClient: &driveFileClient{DriveClient: gdriveClient, service: service},
		compression: NoCompression,
	}

	// Configure the compression algorithm
	if len(compression) > 0 && compression[0] >= NoCompression && compression[0] <= ZipCompression {
		svc.compression = compression[0]
	}

	return svc, nil
}

// UploadDirectory uploads all files in a directory synchronously.
// All intermediate directories are created.
func (svc *GoogleDriveService) UploadDirectory(
	dirname string, drivePath string) (driveFiles []*drive.File, err error) {
	filePaths, err := files.GetAllFiles(dirname)
	if err != nil {
		return nil, fmt.Errorf("failed to read directory: %s - %v", dirname, err)
	}

	fmt.Println("Uploading directory: ", dirname)
	if svc.compression == NoCompression {
		for _, fileName := range filePaths {
			fileInfo, err := os.Stat(fileName)
			if err != nil {
				return nil, fmt.Errorf("failed to get file info: %s -  %v", fileName, err)
			}

			relativePath := files.GetRelativePath(fileName, dirname)
			// Create intermediate directories
			relativePathDir := filepath.Dir(relativePath)
			_, parentId, err := svc.MkdirAll(relativePathDir, drivePath)
			if err != nil {
				return nil, fmt.Errorf("failed to create directory: %s -  %v", relativePathDir, err)
			}

			// Create relative directory name in google drive
			driveFile, err := svc.UploadFile(fileName, fileInfo, parentId)
			if err != nil {
				return nil, err
			}

			driveFiles = append(driveFiles, driveFile)
		}
		return driveFiles, nil
	} else {
		// if dirname ends in / we get .tar.gz or .zip as the name, weird??
		dirname = filepath.Base(dirname)
		archiveFilename, err := svc.CreateDirArchive(dirname, filePaths)
		cleanup := func() { _ = os.Remove(archiveFilename) }
		if err != nil {
			cleanup()
			return nil, fmt.Errorf("error compressing file: %v", err)
		}

		fileInfo, err := os.Stat(archiveFilename)
		if err != nil {
			cleanup()
			return nil, err
		}
		driveFile, err := svc.UploadFile(archiveFilename, fileInfo, drivePath)
		cleanup()
		return []*drive.File{driveFile}, err
	}
}

// SyncDirectory uploads only files that do not already exist in the target
// Drive folder. A local directory gets its own Drive folder named after the
// directory on disk (matching UploadDirectory's layout), and its contents are
// synced into that folder with any relative subdirectories preserved. Existing
// files are listed once per destination folder through gdrive's
// ListFilesInFolder and skipped without being opened or uploaded.
func (svc *GoogleDriveService) SyncDirectory(
	localPath string, parentID string) (uploaded, skipped int, err error) {
	if parentID == "" {
		parentID = driveRootID
	}
	if svc.compression != NoCompression {
		return 0, 0, fmt.Errorf("sync does not support compression")
	}
	if svc.driveClient == nil {
		return 0, 0, fmt.Errorf("drive file client is not configured")
	}

	absPath, err := filepath.Abs(localPath)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to resolve path %q: %w", localPath, err)
	}
	localPath = absPath
	fi, err := os.Stat(localPath)
	if err != nil {
		return 0, 0, fmt.Errorf("cannot access %q: %w", localPath, err)
	}

	state := &syncState{
		ctx:      context.Background(),
		svc:      svc,
		existing: make(map[string]map[string]bool),
		folders:  make(map[string]string),
	}
	rootFolderID := parentID
	type localEntry struct {
		path     string
		relative string
	}
	var entries []localEntry
	if fi.IsDir() {
		rootFolderID, err = state.ensureFolder(parentID, filepath.Base(localPath))
		if err != nil {
			return 0, 0, fmt.Errorf("failed to create folder %q: %w", filepath.Base(localPath), err)
		}
		filePaths, err := files.GetAllFiles(localPath)
		if err != nil {
			return 0, 0, fmt.Errorf("failed to read directory: %s - %v", localPath, err)
		}
		for _, filePath := range filePaths {
			info, err := os.Stat(filePath)
			if err != nil {
				return 0, 0, fmt.Errorf("failed to get file info: %s - %v", filePath, err)
			}
			if info.IsDir() {
				continue
			}
			relative, err := filepath.Rel(localPath, filePath)
			if err != nil {
				return 0, 0, fmt.Errorf("failed to resolve relative path for %q: %w", filePath, err)
			}
			entries = append(entries, localEntry{path: filePath, relative: relative})
		}
	} else if fi.Mode().IsRegular() {
		entries = append(entries, localEntry{
			path:     localPath,
			relative: filepath.Base(localPath),
		})
	} else {
		return 0, 0, fmt.Errorf("%q is not a regular file or directory", localPath)
	}

	for _, entry := range entries {
		destParent := rootFolderID
		relativeDir := filepath.Dir(entry.relative)
		if relativeDir != "." && relativeDir != "" {
			destParent, err = state.ensureFolder(rootFolderID, filepath.ToSlash(relativeDir))
			if err != nil {
				return uploaded, skipped, fmt.Errorf("failed to create directory for %q: %w", entry.path, err)
			}
		}
		existing, err := state.existingFiles(destParent)
		if err != nil {
			return uploaded, skipped, fmt.Errorf("failed to list existing files in %q: %w", destParent, err)
		}
		fileName := filepath.Base(entry.path)
		if existing[fileName] {
			log.Printf("%q already exists; skipping upload\n", fileName)
			skipped++
			continue
		}
		if _, err := svc.driveClient.UploadFile(state.ctx, entry.path, fileName, destParent); err != nil {
			return uploaded, skipped, fmt.Errorf("uploading %q: %w", entry.path, err)
		}
		existing[fileName] = true
		uploaded++
	}
	return uploaded, skipped, nil
}

type syncState struct {
	ctx      context.Context
	svc      *GoogleDriveService
	existing map[string]map[string]bool
	folders  map[string]string
}

func (s *syncState) existingFiles(parentID string) (map[string]bool, error) {
	if names, ok := s.existing[parentID]; ok {
		return names, nil
	}
	infos, err := s.svc.driveClient.ListFilesInFolder(s.ctx, parentID)
	if err != nil {
		return nil, err
	}
	names := make(map[string]bool, len(infos))
	for _, info := range infos {
		names[info.Name] = true
	}
	s.existing[parentID] = names
	return names, nil
}

func (s *syncState) ensureFolder(rootParentID, relativeDir string) (string, error) {
	current := rootParentID
	for _, part := range strings.Split(filepath.ToSlash(relativeDir), "/") {
		if part == "" || part == "." {
			continue
		}
		key := current + "\x00" + part
		if id, ok := s.folders[key]; ok {
			current = id
			continue
		}
		id, err := s.svc.driveClient.EnsureFolder(s.ctx, part, current)
		if err != nil {
			return "", err
		}
		s.folders[key] = id
		current = id
	}
	return current, nil
}

func (svc *GoogleDriveService) UploadFile(
	localPath string, fileInfo fs.FileInfo, drivePath string) (*drive.File, error) {
	// Closure to perform the actual upload
	uploadFunc := func(localPath string) (*drive.File, error) {
		// Upload the file Drive
		file, err := os.Open(localPath)
		if err != nil {
			return nil, fmt.Errorf("failed to open local file: %v", err)
		}
		defer file.Close()

		return GetOrCreateFile(context.Background(), svc, fileInfo.Name(), file, drivePath)
	}

	if svc.compression == NoCompression {
		return uploadFunc(localPath)
	} else {
		archiveFilename, err := svc.CreateFileArchive(localPath)
		cleanup := func() { _ = os.Remove(archiveFilename) }
		if err != nil {
			cleanup()
			return nil, fmt.Errorf("error compressing file: %v", err)
		}
		result, err := uploadFunc(archiveFilename)
		cleanup()
		return result, err
	}
}

func (svc *GoogleDriveService) CreateFileArchive(localPath string) (archive string, err error) {
	switch svc.compression {
	case GZipCompression:
		archive = tarGzipFilename(localPath)
		err = files.GZip([]string{localPath}, archive)
	case ZipCompression:
		archive = zipFilename(localPath)
		err = files.Zip([]string{localPath}, archive)
	case NoCompression:
		return localPath, nil
	default:
		err = fmt.Errorf("unsupported compression algorithm")
	}
	return archive, err
}

func (svc *GoogleDriveService) CreateDirArchive(
	dirname string, paths []string) (archive string, err error) {
	switch svc.compression {
	case GZipCompression:
		archive = tarGzipFilename(dirname)
		err = files.GZip(paths, archive)
	case ZipCompression:
		archive = zipFilename(dirname)
		err = files.Zip(paths, archive)
	case NoCompression:
		return dirname, nil
	default:
		err = fmt.Errorf("unsupported compression algorithm")
	}
	return archive, err
}

// Keep track of created directory IDS
var dirCache = make(map[string]string)

// MkdirAll creates all the directories and returns the map of dir segments to Ids
// Downloads/pdfs -> map["Downloads"]="xhhhsh.......", map["pdfs"]="ufghhd...."
// dirId -> Innermost directory id.
func (svc *GoogleDriveService) MkdirAll(
	dirPath string,
	googledriveParentId string,
) (dirmap map[string]string, dirId string, err error) {

	// Split the directory path into individual directory names.
	dirNames := strings.Split(filepath.ToSlash(dirPath), "/")
	m := make(map[string]string, len(dirNames))

	// Create each directory one at a time.
	var prevDirID string
	var index = 0
	for _, dirName := range dirNames {
		if dirName == "" {
			continue
		}

		if index == 0 {
			prevDirID = googledriveParentId
		}

		// Check if dirName in already cache
		// Must save us a tone of network calls.
		if cachedDirID, ok := dirCache[dirName]; ok {
			m[dirName] = cachedDirID
			prevDirID = cachedDirID
			index++
			continue
		}

		newDir, err := GetOrCreateDirectory(context.Background(), svc.service, dirName, prevDirID)
		if err != nil {
			return nil, "", fmt.Errorf("failed to create directory: %v", err)
		}

		// Add dir to the map
		m[dirName] = newDir.Id
		prevDirID = newDir.Id
		index++
	}
	return m, prevDirID, nil
}

// GetOrCreateDirectory returns the ID of the directory with the given name
// under the given parent directory, creating it if necessary.
func GetOrCreateDirectory(
	ctx context.Context, client *drive.Service, dirName string, parentID string) (*drive.File, error) {
	// Check if the directory already exists.
	query := fmt.Sprintf("mimeType='application/vnd.google-apps.folder' and trashed=false and name='%s' and '%s' in parents", dirName, parentID)
	results, err := client.Files.List().Q(query).PageSize(1).Fields("nextPageToken, files(id)").Do()
	if err != nil {
		return nil, err
	}

	if len(results.Files) > 0 {
		// The directory already exists, return its ID.
		return results.Files[0], nil
	}

	// The directory does not exist, create it.
	newDir := &drive.File{
		Name:     dirName,
		Parents:  []string{parentID},
		MimeType: "application/vnd.google-apps.folder",
	}
	dir, err := client.Files.Create(newDir).Do()
	if err != nil {
		return nil, err
	}
	return dir, nil
}

// GetOrCreateFile returns the ID of the file with the given name
// under the given parent directory, creating it if necessary.
func GetOrCreateFile(
	ctx context.Context, svc *GoogleDriveService, fileName string, media io.Reader, parentID string,
) (*drive.File, error) {
	// Check if the file already exists.
	query := fmt.Sprintf("trashed=false and name='%s' and '%s' in parents", fileName, parentID)
	results, err := svc.service.Files.List().Q(query).PageSize(1).Fields("nextPageToken, files(id)").Do()
	if err != nil {
		return nil, err
	}

	if len(results.Files) > 0 {
		// The file already exists, return its ID.
		log.Printf("%q already exists\n\n", fileName)
		return results.Files[0], nil
	}

	newFile := &drive.File{
		Name:    fileName,
		Parents: []string{parentID},
	}

	file, err := svc.service.Files.Create(newFile).Media(media).Do()
	if err != nil {
		return nil, err
	}
	return file, nil
}

func tarGzipFilename(filename string) string {
	return filename + ".tar.gz"
}

func zipFilename(filename string) string {
	return filename + ".zip"
}
