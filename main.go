/*
Google Drive Uploader
Command line interface for uploading file and folders to google drive.

Enable the Google Drive API: https://console.cloud.google.com/flows/enableapi?apiid=drive.googleapis.com

Create API credentials.json: https://console.cloud.google.com/apis/credentials
*/
package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/abiiranathan/googledrive/auth"
	"github.com/abiiranathan/googledrive/driveapi"
	"github.com/abiiranathan/googledrive/server"
)

var UsageText = `

Usage: googledrive [OPTIONS] <drive_path_id> <local_path_1> [<local_path_2> ...]

Description:
   This program uploads files from local machine to google drive.

Arguments:
   <drive_path_id>       The ID of the drive path to upload files to.
   <local_path_1>        The local path to file or directory to upload.
   [<local_path_2> ...]  Optional additional local paths to be uploaded.

Options:
   -creds <file>        Path to Google API credentials file. Default: credentials.json
   -token <file>        Path to Google Drive token file. Default: token.json
   -port <port>         Server port for handling access tokens. Default: 8888
   -gzip <bool>         Perform gzip compression as .tar.gz on files before upload.
   -zip <bool>          Perform gzip compression as .zip on files before upload.
   -h, --help           Show this help message and exit.

Example:
	googledrive -creds /path/to/creds.json -token /path/to/token.json -port 8080 1pwmMXssnt1I5AORDJcNkHWVeVurTacx15 /home/user/Documents
	googledrive 1pwmMXssnt1I5AORDJcNkHWVeVurTacx15 /home/user/Documents /home/user/Pictures


Enable the Google Drive API: 
   https://console.cloud.google.com/flows/enableapi?apiid=drive.googleapis.com

Create API credentials.json: 
	https://console.cloud.google.com/apis/credentials
`

var (
	credentialsFile string
	tokenFile       string
	RedirectURL     string
	Port            string
	GZipCompress    bool
	ZipCompress     bool
)

var showHelp = flag.Bool("help", false, "Show this help message and exit.")

func init() {
	flag.StringVar(&credentialsFile, "creds", "credentials.json", "Path to Google API credentials file")
	flag.StringVar(&tokenFile, "token", "token.json", "Path to Google Drive token file")
	flag.StringVar(&Port, "port", "8888", "Server Port for handling access tokens")
	flag.BoolVar(&GZipCompress, "gzip", false, "Perform gzip compression as .tar.gz on file before upload")
	flag.BoolVar(&ZipCompress, "zip", false, "Perform ZIP compression as .zip on file before upload")
	flag.Parse()
}

func Usage() {
	fmt.Fprintln(flag.CommandLine.Output(), UsageText)
}

func main() {
	flag.Usage = Usage
	if *showHelp || flag.NArg() < 2 {
		flag.Usage()

		// If the user did not provide enough arguments, we will exit with an error code.
		if flag.NArg() < 2 {
			fmt.Fprintln(flag.CommandLine.Output(), "Error: Missing required arguments: <drive_path_id> and <local_path_1>")
			fmt.Fprintln(flag.CommandLine.Output(), "Use -h or --help for more information.")
			os.Exit(1)
		}
		os.Exit(0)
	}

	RedirectURL = fmt.Sprintf("http://localhost:%s", Port)
	drivePathID := flag.Arg(0)

	// Capture all the paths to upload
	localPaths := []string{}
	for i := 1; i < flag.NArg(); i++ {
		path := flag.Arg(i)
		if path != "" {
			localPaths = append(localPaths, path)
		}
	}

	// If gzip and zip are both true, we will raise an error and exit.
	if GZipCompress && ZipCompress {
		fmt.Fprintln(flag.CommandLine.Output(), "Error: Both -gzip and -zip options cannot be true at the same time.")
		fmt.Fprintln(flag.CommandLine.Output(), "Please choose either gzip or zip compression.")
		os.Exit(1)
	}

	// Initialize the GoogleAuth service
	authSvc := auth.GoogleAuth{
		CredentialFile: credentialsFile,
		TokenFile:      tokenFile,
		RedirectURL:    RedirectURL,
		TokenServer:    server.NewTokenServer(Port),
	}

	// Authenticate with Google Drive API
	client, err := authSvc.GetClient()
	if err != nil {
		log.Fatalf("Failed to create Drive client: %v\n", err)
	}

	var compression driveapi.Compression
	if GZipCompress {
		compression = driveapi.GZipCompression
	} else if ZipCompress {
		compression = driveapi.ZipCompression
	} else {
		compression = driveapi.NoCompression
	}

	// Initialize upload service with the http client
	// Pass in the compression.
	service, err := driveapi.NewGoogleDriveService(client, compression)
	if err != nil {
		log.Fatalf("Failed to create Google Drive service: %v\n", err)
	}

	// Upload all the paths
	if err := upload(service, drivePathID, localPaths...); err != nil {
		log.Fatalf("upload failed: %v\n", err)
	}
}

func upload(svc *driveapi.GoogleDriveService, drivePathID string, localPaths ...string) error {
	for _, localPath := range localPaths {
		fi, err := os.Stat(localPath)
		if err != nil {
			return fmt.Errorf("failed to stat file: %s - %v", localPath, err)
		}

		if fi.IsDir() {
			if _, err := svc.UploadDirectory(localPath, drivePathID); err != nil {
				return fmt.Errorf("failed to upload directory: %s - %v", localPath, err)
			}
		} else {
			if _, err := svc.UploadFile(localPath, fi, drivePathID); err != nil {
				return fmt.Errorf("failed to upload file: %s - %v", localPath, err)
			}
		}
	}
	return nil
}
