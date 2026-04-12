package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"time"

	"github.com/abiiranathan/googledrive/server"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/drive/v2"
)

// GoogleAuth handles the authentication flow for Google Drive API.
type GoogleAuth struct {
	// Path to credentials.json for your google cloud API.
	CredentialFile string

	// Where to PoST the token following authentication.
	RedirectURL string

	// filename where to save the token(or where token.json is located)
	TokenFile string

	// The TokenServer to handle access token requests.
	TokenServer *server.AccessTokenServer
}

// GetClient reads credentials.json and configures an *http.Client with the access_token.
// If the access token does not exist, its created by running the web authorization flow and saved to a file for later use.
func (auth *GoogleAuth) GetClient() (*http.Client, error) {
	// Read the Google API credentials from a file
	credentials, err := os.ReadFile(auth.CredentialFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read credentials file: %v", err)
	}

	// Set up the Google OAuth2 config
	config, err := google.ConfigFromJSON(credentials, drive.DriveScope)
	if err != nil {
		return nil, fmt.Errorf("failed to parse credentials file: %v", err)
	}

	// Set the redirect url
	config.RedirectURL = auth.RedirectURL

	// Get a new token
	token, err := auth.getToken(config, auth.TokenFile)
	if err != nil {
		return nil, fmt.Errorf("failed to get token: %v", err)
	}

	// Create a new HTTP client with the token
	return config.Client(context.Background(), token), nil
}

// getToken retrieves a token from a file or initiates the web authorization flow if the token is not available or invalid.
// It returns an error if the token cannot be obtained or saved.
func (auth *GoogleAuth) getToken(config *oauth2.Config, tokenFile string) (*oauth2.Token, error) {
	token, err := tokenFromFile(tokenFile)
	if err == nil {
		return token, nil
	}

	// Get a new token from the user
	token, err = auth.getTokenFromWeb(context.Background(), config)
	if err != nil {
		return nil, fmt.Errorf("failed to get token from web authorization: %v", err)
	}

	// Save the token to a file for later use
	err = saveToken(tokenFile, token)
	if err != nil {
		return nil, fmt.Errorf("failed to save token: %v", err)
	}
	return token, nil
}

// tokenFromFile retrieves a token from a given file path.
// It returns an error if the file cannot be read or the token cannot be decoded into an oauth2.Token.
func tokenFromFile(file string) (*oauth2.Token, error) {
	// Try to read the token from a file
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	token := &oauth2.Token{}
	err = json.NewDecoder(f).Decode(token)
	return token, err
}

// saveToken saves a token to a file path. It returns an error if it fails to write the file.
func saveToken(file string, token *oauth2.Token) error {
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	defer f.Close()
	err = json.NewEncoder(f).Encode(token)
	return err
}

// getTokenFromWeb starts a local server to receive the authorization code
// and exchanges it for an access token. It returns an error if the process fails or times out.
func (auth *GoogleAuth) getTokenFromWeb(ctx context.Context, config *oauth2.Config) (*oauth2.Token, error) {
	// Derive a 1-minute timeout context
	ctx, cancel := context.WithTimeout(ctx, 1*time.Minute)
	defer cancel()

	// Generate auth URL
	authURL := config.AuthCodeURL("state-token", oauth2.AccessTypeOffline)

	fmt.Printf("Authorize this app by visiting:\n%v\n\n", authURL)

	// Skip browser auto-open in servers.
	display := os.Getenv("DISPLAY")
	if display == "" {
		fmt.Println("No DISPLAY environment variable found. Skipping browser auto-open and waiting for manual authorization.")
	} else {
		// Try to open browser automatically (best effort)
		if err := openBrowser(authURL); err != nil {
			fmt.Println("Could not open browser automatically. Please open the URL manually.")
		}
	}

	tokenChan := make(chan string, 1)

	// Start token server
	go auth.TokenServer.Run(ctx, tokenChan)

	fmt.Println("Waiting for authorization (1m timeout)...")

	var code string
	select {
	case code = <-tokenChan:
		// received code
	case <-ctx.Done():
		return nil, fmt.Errorf("timeout waiting for authorization: %w", ctx.Err())
	}

	// Exchange authorization code for token
	token, err := config.Exchange(ctx, code)
	if err != nil {
		return nil, fmt.Errorf("failed to exchange authorization code: %w", err)
	}

	return token, nil
}

// openBrowser tries to open the URL in a browser, depending on the OS.
// It returns an error if the command fails or the platform is unsupported.
func openBrowser(url string) error {
	var cmd *exec.Cmd

	switch runtime.GOOS {
	case "linux":
		cmd = exec.Command("xdg-open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		return fmt.Errorf("unsupported platform")
	}

	return cmd.Start()
}
