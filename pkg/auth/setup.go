// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"bufio"
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/eat-pray-ai/yutu/pkg/utils"
	"golang.org/x/oauth2/google"
)

const (
	youtubeDataAPI      = "youtube.googleapis.com"
	youtubeAnalyticsAPI = "youtubeanalytics.googleapis.com"
	youtubeReportingAPI = "youtubereporting.googleapis.com"

	gcloudInstallURL    = "https://cloud.google.com/sdk/docs/install"
	gcpCreateProjectURL = "https://console.cloud.google.com/projectcreate"
	gcpAuthOverviewURL  = "https://console.cloud.google.com/auth/overview"
	gcpAuthAudienceURL  = "https://console.cloud.google.com/auth/audience"
	gcpAuthClientsURL   = "https://console.cloud.google.com/auth/clients"
	gcpDataAPIURL       = "https://console.cloud.google.com/apis/api/youtube.googleapis.com/overview"
)

// Setup runs the interactive `yutu auth setup` wizard (gcloud + manual Console fallback).
func (s *svc) Setup() error {
	s.scanner = bufio.NewScanner(s.in)

	if s.dryRun {
		_, _ = fmt.Fprintln(s.errOut, "DRY RUN — no changes will be made.")
	}

	if _, err := exec.LookPath(s.gcloudBin); err != nil {
		_, _ = fmt.Fprintf(
			s.errOut,
			"gcloud CLI not found; follow the Google Cloud Console steps below.\n"+
				"(Install gcloud from %s to automate project and API setup.)\n\n",
			gcloudInstallURL,
		)
		s.printManualGuide()
		if !s.canPrompt() {
			return nil
		}
		return s.finishClientAndLogin()
	}

	if err := s.ensureAccount(); err != nil {
		return err
	}
	if err := s.ensureProject(); err != nil {
		return err
	}
	if err := s.enableYouTubeAPIs(); err != nil {
		return err
	}

	s.printOAuthSteps()
	if !s.canPrompt() {
		return nil
	}
	return s.finishClientAndLogin()
}

func (s *svc) canPrompt() bool {
	return s.interactive && !s.dryRun && utils.IsInteractive(s.in)
}

func (s *svc) gcloud(args ...string) (string, error) {
	var out []byte
	var err error
	if s.runCmd != nil {
		out, err = s.runCmd(args...)
	} else {
		cmd := exec.CommandContext(s.ctx, s.gcloudBin, args...)
		cmd.Env = append(os.Environ(), "CLOUDSDK_CORE_DISABLE_PROMPTS=1")
		out, err = cmd.CombinedOutput()
	}
	return strings.TrimSpace(string(out)), err
}

func (s *svc) ensureAccount() error {
	acct, err := s.gcloud("config", "get-value", "account")
	if err == nil && acct != "" && acct != "(unset)" {
		_, _ = fmt.Fprintf(s.errOut, "Using gcloud account: %s\n", acct)
		return nil
	}
	if s.dryRun {
		_, _ = fmt.Fprintln(s.errOut, "No active gcloud account (run `gcloud auth login` first).")
		return nil
	}
	return errors.New("no active gcloud account: run `gcloud auth login` first")
}

func (s *svc) ensureProject() error {
	if s.project != "" {
		if s.dryRun {
			_, _ = fmt.Fprintf(s.errOut, "Would use GCP project: %s\n", s.project)
			return nil
		}
		if out, err := s.gcloud("config", "set", "project", s.project); err != nil {
			return fmt.Errorf("set gcloud project %q: %s", s.project, cmp.Or(out, err.Error()))
		}
		_, _ = fmt.Fprintf(s.errOut, "Using GCP project: %s\n", s.project)
		return nil
	}

	current, _ := s.gcloud("config", "get-value", "project")
	if current == "(unset)" {
		current = ""
	}

	if !s.canPrompt() {
		if current != "" {
			WithProject(current)(s)
			_, _ = fmt.Fprintf(s.errOut, "Using current gcloud project: %s\n", s.project)
			return nil
		}
		return errors.New("no GCP project configured: pass --project <id> or run `gcloud config set project <id>`")
	}

	if current != "" {
		useCurrent, err := utils.PromptYesNo(s.scanner, s.errOut, fmt.Sprintf("Use current GCP project %q?", current), true)
		if err != nil {
			return err
		}
		if useCurrent {
			WithProject(current)(s)
			return nil
		}
	}

	createNew, err := utils.PromptYesNo(s.scanner, s.errOut, "Create a new GCP project?", current == "")
	if err != nil {
		return err
	}

	for {
		projectID, err := utils.Prompt(s.scanner, s.errOut, "GCP project ID: ")
		if err != nil {
			return err
		}
		if projectID == "" {
			_, _ = fmt.Fprintln(s.errOut, "Project ID cannot be empty.")
			continue
		}
		if createNew {
			_, _ = fmt.Fprintf(s.errOut, "Creating project %q...\n", projectID)
			if out, err := s.gcloud("projects", "create", projectID); err != nil {
				_, _ = fmt.Fprintf(s.errOut, "Failed to create project %q: %s\n", projectID, cmp.Or(out, err.Error()))
				retry, retryErr := utils.PromptYesNo(s.scanner, s.errOut, "Try another project ID?", true)
				if retryErr != nil {
					return retryErr
				}
				if !retry {
					return fmt.Errorf("create project %q: %s", projectID, cmp.Or(out, err.Error()))
				}
				continue
			}
		}
		if out, err := s.gcloud("config", "set", "project", projectID); err != nil {
			return fmt.Errorf("set gcloud project %q: %s", projectID, cmp.Or(out, err.Error()))
		}
		WithProject(projectID)(s)
		return nil
	}
}

func (s *svc) enableYouTubeAPIs() error {
	apis := []string{youtubeDataAPI}
	if s.canPrompt() {
		if yes, err := utils.PromptYesNo(s.scanner, s.errOut, "Also enable YouTube Analytics API (optional)?", false); err != nil {
			return err
		} else if yes {
			apis = append(apis, youtubeAnalyticsAPI)
		}
		if yes, err := utils.PromptYesNo(s.scanner, s.errOut, "Also enable YouTube Reporting API (optional)?", false); err != nil {
			return err
		} else if yes {
			apis = append(apis, youtubeReportingAPI)
		}
	}

	if s.dryRun {
		_, _ = fmt.Fprintf(s.errOut, "Would enable APIs on %s: %s\n", s.project, strings.Join(apis, ", "))
		return nil
	}

	_, _ = fmt.Fprintf(s.errOut, "Enabling %s...\n", strings.Join(apis, ", "))
	args := append([]string{"services", "enable"}, apis...)
	args = append(args, "--project", s.project)
	if out, err := s.gcloud(args...); err != nil {
		return fmt.Errorf("enable YouTube APIs: %s", cmp.Or(out, err.Error()))
	}
	_, _ = fmt.Fprintf(s.errOut, "Enabled %s\n", strings.Join(apis, ", "))
	return nil
}

func (s *svc) finishClientAndLogin() error {
	if err := s.saveClientCredentials(); err != nil {
		return err
	}

	runLogin := s.forceLogin
	if !runLogin && utils.IsInteractive(s.out) {
		var err error
		runLogin, err = utils.PromptYesNo(s.scanner, s.errOut, "Run `yutu auth login` now?", true)
		if err != nil {
			return err
		}
	}
	if !runLogin {
		_, err := fmt.Fprintln(s.out, "Run `yutu auth login` to authenticate.")
		return err
	}

	s.forceLogin = true
	if _, err := s.GetService(); err != nil {
		return err
	}
	_, err := fmt.Fprintln(s.out, "Authenticated successfully.")
	return err
}

func (s *svc) saveClientCredentials() error {
	if s.oauthConfig != nil && s.oauthConfig.ClientID != "" {
		useExisting, err := utils.PromptYesNo(s.scanner, s.errOut,
			fmt.Sprintf("Use existing client_secret.json (%s) at %s?", s.oauthConfig.ClientID, s.clientMeta.path),
			true,
		)
		if err != nil {
			return err
		}
		if useExisting {
			_, _ = fmt.Fprintf(s.out, "Using existing client secret at %s\n", s.clientMeta.path)
			return nil
		}
	}

	var data []byte
	for len(data) == 0 {
		rawPath, err := utils.Prompt(s.scanner, s.errOut, "Path to downloaded client_secret.json (or leave empty to paste Client ID & Secret): ")
		if err != nil {
			return err
		}
		rawPath = strings.Trim(rawPath, `"'`)
		if rawPath == "" {
			data, err = s.promptClientIDAndSecret()
			if err != nil {
				return err
			}
			break
		}

		in, readErr := readAuthFile(rawPath, nil)
		if readErr != nil {
			_, _ = fmt.Fprintf(s.errOut, "Could not read %q: %v\n", rawPath, readErr)
			continue
		}
		if _, parseErr := google.ConfigFromJSON([]byte(in.content), s.scopes...); parseErr != nil {
			_, _ = fmt.Fprintf(s.errOut, "Invalid OAuth client JSON: %v\n", parseErr)
			continue
		}
		data = []byte(in.content)
	}

	if err := utils.WriteEncryptedFile(s.clientMeta.path, data, 0o600); err != nil {
		return fmt.Errorf("%s (%s): %w", saveClientFailed, s.clientMeta.path, err)
	}
	WithOAuthClient(s.clientMeta.path, nil)(s)
	_, _ = fmt.Fprintf(s.out, "Saved encrypted client secret to %s\n", s.clientMeta.path)
	return nil
}

func (s *svc) promptClientIDAndSecret() ([]byte, error) {
	var clientID, clientSecret string
	for clientID == "" {
		var err error
		clientID, err = utils.Prompt(s.scanner, s.errOut, "OAuth Client ID: ")
		if err != nil {
			return nil, err
		}
	}
	for clientSecret == "" {
		var err error
		clientSecret, err = utils.Prompt(s.scanner, s.errOut, "OAuth Client Secret: ")
		if err != nil {
			return nil, err
		}
	}
	return buildDesktopClientJSON(clientID, clientSecret, s.project)
}

func buildDesktopClientJSON(clientID, clientSecret, projectID string) ([]byte, error) {
	installed := map[string]any{
		"client_id":                   clientID,
		"client_secret":               clientSecret,
		"auth_uri":                    "https://accounts.google.com/o/oauth2/auth",
		"token_uri":                   "https://oauth2.googleapis.com/token",
		"auth_provider_x509_cert_url": "https://www.googleapis.com/oauth2/v1/certs",
		"redirect_uris":               []string{"http://localhost"},
	}
	if projectID != "" {
		installed["project_id"] = projectID
	}
	data, err := json.Marshal(map[string]any{"installed": installed}, jsontext.WithIndent("  "))
	if err != nil {
		return nil, fmt.Errorf("marshal client secret: %w", err)
	}
	if _, err := google.ConfigFromJSON(data, DefaultScopes...); err != nil {
		return nil, fmt.Errorf("validate client secret: %w", err)
	}
	return data, nil
}

func (s *svc) printManualGuide() {
	_, _ = fmt.Fprintf(
		s.errOut,
		"Manual Google Cloud Console setup:\n"+
			"  1. Create or select a GCP project: %s\n"+
			"  2. Enable YouTube Data API v3: %s%s\n"+
			"     (Optional: YouTube Analytics API, YouTube Reporting API)\n",
		gcpCreateProjectURL,
		gcpDataAPIURL, s.projectQuery,
	)
	s.printOAuthSteps()
}

func (s *svc) printOAuthSteps() {
	_, _ = fmt.Fprintf(
		s.errOut,
		"\nOAuth setup in Google Cloud Console (Google Auth Platform):\n"+
			"  - Overview:      %s%s\n"+
			"    Click Get started -> set App name & email -> Audience: External -> Create.\n"+
			"  - Audience:      %s%s\n"+
			"    Add your Google account under Test users.\n"+
			"  - Clients:       %s%s\n"+
			"    Click Create client -> Desktop app -> Create, then download JSON (or copy Client ID & Secret).\n"+
			"  - Save location: %s\n\n",
		gcpAuthOverviewURL, s.projectQuery,
		gcpAuthAudienceURL, s.projectQuery,
		gcpAuthClientsURL, s.projectQuery,
		s.clientMeta.path,
	)
}
