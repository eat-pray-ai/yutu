// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
)

func TestGoogleTokenVerifier(t *testing.T) {
	tests := []struct {
		name       string
		token      string
		handler    http.HandlerFunc
		wantErr    error
		wantUserID string
		wantScopes []string
		wantRawTok string
	}{
		{
			name:  "valid token",
			token: "valid-google-token",
			handler: func(w http.ResponseWriter, r *http.Request) {
				if got := r.URL.Query().Get("access_token"); got != "valid-google-token" {
					t.Errorf("access_token = %q, want valid-google-token", got)
				}
				_ = json.MarshalWrite(
					w, map[string]any{
						"expires_in": 3600,
						"scope":      "https://www.googleapis.com/auth/youtube https://www.googleapis.com/auth/youtube.force-ssl https://www.googleapis.com/auth/youtube.channel-memberships.creator",
						"user_id":    "user-123",
					},
				)
			},
			wantUserID: "user-123",
			wantScopes: DefaultScopes,
			wantRawTok: "valid-google-token",
		},
		{
			name:  "invalid token",
			token: "bad-token",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.MarshalWrite(w, map[string]string{"error": "invalid_token"})
			},
			wantErr: sdkauth.ErrInvalidToken,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := withRoundTripClient(t, func(r *http.Request) (*http.Response, error) {
				rec := httptest.NewRecorder()
				tt.handler(rec, r)
				return rec.Result(), nil
			})
			info, err := GoogleTokenVerifier(ctx, tt.token, nil)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("verifier() error = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("verifier() unexpected error = %v", err)
			}
			if info.UserID != tt.wantUserID {
				t.Errorf("UserID = %q, want %q", info.UserID, tt.wantUserID)
			}
			if !slices.Equal(info.Scopes, tt.wantScopes) {
				t.Errorf("Scopes = %v, want %v", info.Scopes, tt.wantScopes)
			}
			if raw, ok := info.Extra["access_token"]; !ok || raw != tt.wantRawTok {
				t.Errorf("Extra[access_token] = %v, want %q", raw, tt.wantRawTok)
			}
			if info.Expiration.IsZero() {
				t.Error("expected non-zero expiration")
			}
		})
	}
}
