// Command googledrive uploads local files/directories to Google Drive
// or downloads files from Google Drive to the local filesystem.
//
// Subcommands:
//
//	upload    [--parent <folder_id>] --paths <path>[,<path>...]
//	sync      [--parent <folder_id>] --paths <path>[,<path>...]
//	download  --file-id <id> --output <local_path>
//
// `sync` uploads only files missing from the destination Drive folder. It
// lists existing files once per folder through github.com/abiiranathan/gdrive
// and maps each local directory to a Drive folder with the same name on disk
// (preserving any relative subdirectories), so uploads stay grouped beside
// the database dumps without mixing files together.
//
// Global flags (--creds, --token, --port, --gzip, --zip) may appear before
// the subcommand name. Run with --help for the full reference.
//
// Enable the Google Drive API:
//
//	https://console.cloud.google.com/flows/enableapi?apiid=drive.googleapis.com
//
// Create API credentials.json:
//
//	https://console.cloud.google.com/apis/credentials
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/abiiranathan/gdrive"
	"github.com/abiiranathan/googledrive/auth"
	"github.com/abiiranathan/googledrive/driveapi"
	"github.com/abiiranathan/googledrive/internal/config"
	"github.com/abiiranathan/googledrive/internal/downloader"
	"github.com/abiiranathan/googledrive/internal/uploader"
	"github.com/abiiranathan/googledrive/server"
)

// Version is set at build time using -ldflags.
// It should be a semantic version string like "v1.2.3" or "1.2.3".
var (
	Version   = "dev"
	Commit    = "none"
	BuildDate = "unknown"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version", "-v", "version":
			fmt.Printf("googledrive version: %s\nCommit: %s\nBuilt At: %s\n", Version, Commit, BuildDate)
			os.Exit(0)
		}
	}

	cfg := config.Parse()

	// Build the shared OAuth2 HTTP client used by both subcommands.
	authSvc := auth.GoogleAuth{
		CredentialFile: cfg.CredentialsFile,
		TokenFile:      cfg.TokenFile,
		RedirectURL:    cfg.RedirectURL(),
		TokenServer:    server.NewTokenServer(cfg.Port),
	}

	httpClient, err := authSvc.GetClient()
	if err != nil {
		log.Fatalf("auth: failed to create Drive client: %v", err)
	}

	ctx := context.Background()

	if cfg.Download {
		// ── download subcommand ───────────────────────────────────────────────
		driveClient, err := gdrive.NewDriveClient(ctx, httpClient)
		if err != nil {
			log.Fatalf("downloader: failed to initialise gdrive client: %v", err)
		}

		dl := downloader.New(driveClient)
		if err := dl.Download(ctx, cfg.FileID, cfg.OutputPath); err != nil {
			log.Fatalf("downloader: %v", err)
		}
		return
	}

	// ── upload / sync subcommands ─────────────────────────────────────────────
	driveSvc, err := driveapi.NewGoogleDriveService(httpClient, cfg.Compression())
	if err != nil {
		log.Fatalf("uploader: failed to create Google Drive service: %v", err)
	}

	ul := uploader.New(driveSvc)
	if cfg.Sync {
		if err := ul.Sync(cfg.DriveParentID, cfg.LocalPaths...); err != nil {
			log.Fatalf("sync: %v", err)
		}
		return
	}
	if err := ul.Upload(cfg.DriveParentID, cfg.LocalPaths...); err != nil {
		log.Fatalf("uploader: %v", err)
	}
}
