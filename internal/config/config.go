// Package config parses and validates command-line flags for the googledrive CLI.
// All configuration is centralised here so that other packages remain flag-agnostic.
//
// Two subcommands are exposed:
//
//	upload    – send local files or directories to Google Drive.
//	download  – fetch a file from Google Drive to the local filesystem.
package config

import (
	"fmt"
	"log"
	"os"

	"github.com/abiiranathan/goflag"
	"github.com/abiiranathan/googledrive/driveapi"
)

// DriveRoot is the sentinel value used by the Google Drive API to refer to the
// authenticated user's root folder. Passing it as a parent ID uploads files to
// the top level of My Drive.
const DriveRoot = "root"

// Config holds all runtime configuration derived from command-line flags.
type Config struct {
	// CredentialsFile is the path to the Google API OAuth2 credentials JSON.
	CredentialsFile string

	// TokenFile is the path to the cached OAuth2 token JSON.
	TokenFile string

	// Port is the local TCP port used by the OAuth2 callback server.
	Port string

	// GZip indicates that uploads should be compressed as .tar.gz.
	GZip bool

	// Zip indicates that uploads should be compressed as .zip.
	Zip bool

	// Download is true when the download subcommand was invoked.
	Download bool

	// Sync is true when the sync subcommand was invoked.
	Sync bool

	// DriveParentID is the destination folder ID for uploads.
	// Defaults to DriveRoot when --parent is not supplied.
	DriveParentID string

	// LocalPaths are the local files or directories to upload.
	LocalPaths []string

	// FileID is the Google Drive file ID to download (download subcommand only).
	FileID string

	// OutputPath is the local destination for the downloaded file (download subcommand only).
	OutputPath string
}

// RedirectURL returns the OAuth2 redirect URL built from the configured port.
func (c *Config) RedirectURL() string {
	return fmt.Sprintf("http://localhost:%s", c.Port)
}

// Compression returns the driveapi.Compression value that corresponds to the
// chosen compression flags. GZip and Zip are mutually exclusive; Parse enforces this.
func (c *Config) Compression() driveapi.Compression {
	switch {
	case c.GZip:
		return driveapi.GZipCompression
	case c.Zip:
		return driveapi.ZipCompression
	default:
		return driveapi.NoCompression
	}
}

// Parse builds the CLI using goflag, parses os.Args, runs the matched
// subcommand handler (which populates the returned *Config), and validates
// the result. It terminates the process on any error.
func Parse() *Config {
	cfg := &Config{
		CredentialsFile: "credentials.json",
		TokenFile:       "token.json",
		Port:            "8888",
	}

	cli := goflag.New()

	// ── Global flags (available to both subcommands) ──────────────────────────
	cli.FilePath("creds", "c", &cfg.CredentialsFile, "Path to Google API credentials JSON file").Required()
	cli.String("token", "t", &cfg.TokenFile, "Path to cached OAuth2 token JSON file")
	cli.String("port", "P", &cfg.Port, "Local port for the OAuth2 callback server")
	cli.Bool("gzip", "g", &cfg.GZip, "Compress uploads as .tar.gz before sending")
	cli.Bool("zip", "z", &cfg.Zip, "Compress uploads as .zip before sending")

	// ── upload subcommand ─────────────────────────────────────────────────────
	// The handler runs after a successful parse; it copies subcommand-local
	// variables into cfg so the rest of the program only consults *Config.
	var (
		uploadParent string
		uploadPaths  []string
	)

	cli.SubCommand("upload", "Upload local files or directories to Google Drive", func() {
		if uploadParent == "" {
			uploadParent = DriveRoot
		}
		cfg.DriveParentID = uploadParent
		cfg.LocalPaths = uploadPaths
	}).
		String("parent", "p", &uploadParent,
			"Drive folder ID to upload into (omit to upload to Drive root)").
		StringSlice("paths", "f", &uploadPaths, "Comma-separated local file or directory paths to upload").
		Required()

	// ── sync subcommand ───────────────────────────────────────────────────────
	var (
		syncParent string
		syncPaths  []string
	)

	cli.SubCommand("sync", "Upload only files missing from the destination Drive folder", func() {
		if syncParent == "" {
			syncParent = DriveRoot
		}
		cfg.Sync = true
		cfg.DriveParentID = syncParent
		cfg.LocalPaths = syncPaths
	}).
		String("parent", "p", &syncParent,
			"Drive folder ID to upload into (omit to upload to Drive root)").
		StringSlice("paths", "f", &syncPaths, "Comma-separated local file or directory paths to sync").
		Required()

	// ── download subcommand ───────────────────────────────────────────────────
	cli.SubCommand("download", "Download a file from Google Drive to the local filesystem", func() {
		cfg.Download = true
	}).
		String("file-id", "i", &cfg.FileID, "Google Drive file ID to download").Required().
		String("output", "o", &cfg.OutputPath, "Local path to save the downloaded file").Required()

	// ── Parse ─────────────────────────────────────────────────────────────────
	subcmd, err := cli.Parse(os.Args)
	if err != nil {
		log.Fatalf("error: %v\nRun with --help for usage.\n", err)
	}

	if subcmd == nil {
		log.Fatalln("error: a subcommand is required (upload, sync or download)\nRun with --help for usage.")
	}

	// Execute the matched subcommand handler to populate cfg.
	subcmd.Handler()

	// ── Post-parse validation ─────────────────────────────────────────────────
	if !cfg.Download && cfg.GZip && cfg.Zip {
		log.Fatalln("error: --gzip and --zip are mutually exclusive; choose one compression format")
	}
	if cfg.Sync && (cfg.GZip || cfg.Zip) {
		log.Fatalln("error: sync does not support --gzip or --zip compression")
	}

	return cfg
}
