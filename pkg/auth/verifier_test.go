// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"golang.org/x/oauth2"
)

func TestGoogleTokenVerifier(t *testing.T) {
	tests := []struct {
		name       string
		token      string
		handler    http.HandlerFunc
		wantErr    error
		wantUserID string
		wantScopes int
		wantRawTok string
	}{
		{
			name:  "valid token",
			token: "valid-google-token",
			handler: func(w http.ResponseWriter, r *http.Request) {
				token := r.URL.Query().Get("access_token")
				if token != "valid-google-token" {
					w.WriteHeader(http.StatusBadRequest)
					_ = json.MarshalWrite(w, map[string]string{"error": "invalid_token"})
					return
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
			wantScopes: 3,
			wantRawTok: "valid-google-token",
		},
		{
			name:  "invalid token",
			token: "bad-token",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.MarshalWrite(w, map[string]string{"error": "invalid_token"})
			},
			wantErr: sdkauth.ErrInvalidToken,
		},
		{
			name:  "server error",
			token: "any-token",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			},
			wantErr: sdkauth.ErrInvalidToken,
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				client := &http.Client{
					Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
						rec := httptest.NewRecorder()
						tt.handler(rec, r)
						return rec.Result(), nil
					}),
				}
				ctx := context.WithValue(t.Context(), oauth2.HTTPClient, client)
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
				if len(info.Scopes) != tt.wantScopes {
					t.Errorf("Scopes = %v, want %d scopes", info.Scopes, tt.wantScopes)
				}
				raw, ok := info.Extra["access_token"]
				if !ok || raw != tt.wantRawTok {
					t.Errorf("Extra[access_token] = %v, want %q", raw, tt.wantRawTok)
				}
				if info.Expiration.IsZero() {
					t.Error("expected non-zero expiration")
				}
			},
		)
	}
}
