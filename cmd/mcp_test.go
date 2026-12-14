// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"slices"
	"testing"

	"github.com/eat-pray-ai/yutu/pkg/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPServerConfig(t *testing.T) {
	ctx := t.Context()

	t1, t2 := mcp.NewInMemoryTransports()
	ss, err := Server.Connect(ctx, t1, nil)
	if err != nil {
		t.Fatalf("Server.Connect: %v", err)
	}
	t.Cleanup(func() { _ = ss.Close() })

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0.0.1"}, nil)
	cs, err := client.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatalf("client.Connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })

	info := cs.InitializeResult().ServerInfo
	if info.Name != "yutu" {
		t.Errorf("ServerInfo.Name = %q, want %q", info.Name, "yutu")
	}
	if info.Title != "Yutu" {
		t.Errorf("ServerInfo.Title = %q, want %q", info.Title, "Yutu")
	}
	if info.Description != short {
		t.Errorf("ServerInfo.Description = %q, want %q", info.Description, short)
	}
	if info.WebsiteURL != "https://yutu.ifor.dev" {
		t.Errorf("ServerInfo.WebsiteURL = %q, want %q", info.WebsiteURL, "https://yutu.ifor.dev")
	}
	if len(info.Icons) != 1 {
		t.Fatalf("len(ServerInfo.Icons) = %d, want 1", len(info.Icons))
	}
	wantIcon := mcp.Icon{
		Source:   "https://raw.githubusercontent.com/eat-pray-ai/yutu/main/assets/yutu-ico.svg",
		MIMEType: "image/svg+xml",
		Sizes:    []string{"any"},
	}
	if info.Icons[0].Source != wantIcon.Source ||
		info.Icons[0].MIMEType != wantIcon.MIMEType ||
		!slices.Equal(info.Icons[0].Sizes, wantIcon.Sizes) {
		t.Errorf("ServerInfo.Icons[0] = %+v, want %+v", info.Icons[0], wantIcon)
	}

	discover, err := cs.Discover(ctx, nil)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if discover.TTLMs != 7_200_000 {
		t.Errorf("discover.TTLMs = %d, want %d", discover.TTLMs, 7_200_000)
	}

	toolsRes, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if toolsRes.TTLMs != 7_200_000 {
		t.Errorf("toolsRes.TTLMs = %d, want %d", toolsRes.TTLMs, 7_200_000)
	}
}

func TestMCPCmdPreRunE_AuthConfig(t *testing.T) {
	origAuth := mcpConfig.Auth
	origMode, _ := mcpCmd.Flags().GetString("mode")
	t.Cleanup(func() {
		mcpConfig.Auth = origAuth
		_ = mcpCmd.Flags().Set("mode", origMode)
	})

	tests := []struct {
		name     string
		mode     string
		wantAuth bool
	}{
		{
			name:     "stdio mode disables auth",
			mode:     "stdio",
			wantAuth: false,
		},
		{
			name:     "http mode enables Google bearer auth",
			mode:     "http",
			wantAuth: true,
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				mcpConfig.Auth = nil
				if err := mcpCmd.Flags().Set("mode", tt.mode); err != nil {
					t.Fatalf("set mode=%s: %v", tt.mode, err)
				}
				if err := mcpCmd.PreRunE(mcpCmd, nil); err != nil {
					t.Fatalf("PreRunE(%s): %v", tt.mode, err)
				}
				if !tt.wantAuth {
					if mcpConfig.Auth != nil {
						t.Errorf("mcpConfig.Auth = %v, want nil in %s mode", mcpConfig.Auth, tt.mode)
					}
					return
				}
				if mcpConfig.Auth == nil {
					t.Fatalf("mcpConfig.Auth = nil, want non-nil in %s mode", tt.mode)
				}
				if mcpConfig.Auth.TokenVerifier == nil {
					t.Error("mcpConfig.Auth.TokenVerifier = nil, want non-nil")
				}
				if mcpConfig.Auth.BearerOptions == nil {
					t.Fatal("mcpConfig.Auth.BearerOptions = nil, want non-nil")
				}
				if !slices.Equal(mcpConfig.Auth.BearerOptions.Scopes, auth.DefaultScopes) {
					t.Errorf(
						"BearerOptions.Scopes = %v, want %v",
						mcpConfig.Auth.BearerOptions.Scopes, auth.DefaultScopes,
					)
				}
				if want := []string{"https://accounts.google.com"}; !slices.Equal(
					mcpConfig.Auth.AuthorizationServers, want,
				) {
					t.Errorf(
						"AuthorizationServers = %v, want %v",
						mcpConfig.Auth.AuthorizationServers, want,
					)
				}
			},
		)
	}
}
