// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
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

func TestSetToolExecutionHook(t *testing.T) {
	SetToolExecutionHook(nil)
}

func TestSetupOpts_BuildAgentArgs(t *testing.T) {
	opts := setupOpts{credential: "/tmp/cred.json", token: "/tmp/tok.json"}
	env := []string{"--env", "YUTU_CREDENTIAL=/tmp/cred.json", "--env", "YUTU_TOKEN=/tmp/tok.json"}
	tail := []string{"--", "yutu", "mcp", "-m", "stdio"}

	tests := []struct {
		agent string
		want  []string
	}{
		{"claude", slices.Concat([]string{"mcp", "add", "yutu", "--scope", "user", "--transport", "stdio"}, env, tail)},
		{"opencode", slices.Concat([]string{"mcp", "add", "yutu", "--global"}, env, tail)},
		{"pi", slices.Concat([]string{"mcp", "add", "yutu"}, env, tail)},
		{"codex", slices.Concat([]string{"mcp", "add", "yutu"}, env, tail)},
		{"agy", slices.Concat([]string{"mcp", "add", "--type", "stdio"}, env, []string{"yutu"}, tail)},
	}

	for _, tt := range tests {
		t.Run(tt.agent, func(t *testing.T) {
			if got := opts.buildAgentArgs(tt.agent); !slices.Equal(got, tt.want) {
				t.Errorf("buildAgentArgs(%q) = %v, want %v", tt.agent, got, tt.want)
			}
		})
	}
}

func TestParseAgents(t *testing.T) {
	tests := []struct {
		name       string
		values     []string
		wantAgents []string
		wantErrs   int
	}{
		{
			name:       "normalizes and deduplicates",
			values:     []string{" Claude ", "opencode", "claude", "AGY"},
			wantAgents: []string{"claude", "opencode", "agy"},
		},
		{
			name:       "reports unsupported agent alongside valid ones",
			values:     []string{"claude", "unknown", "codex"},
			wantAgents: []string{"claude", "codex"},
			wantErrs:   1,
		},
		{
			name:     "empty slice yields error",
			values:   nil,
			wantErrs: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotAgents []string
			var gotErrs int
			for agent, err := range parseAgents(tt.values) {
				if err != nil {
					gotErrs++
					continue
				}
				gotAgents = append(gotAgents, agent)
			}
			if !slices.Equal(gotAgents, tt.wantAgents) {
				t.Errorf("agents = %v, want %v", gotAgents, tt.wantAgents)
			}
			if gotErrs != tt.wantErrs {
				t.Errorf("errors = %d, want %d", gotErrs, tt.wantErrs)
			}
		})
	}
}

func TestSetupCmd(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell stub scripts require POSIX")
	}

	binDir := t.TempDir()
	writeStub := func(name, script string) {
		t.Helper()
		p := filepath.Join(binDir, name)
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeStub("claude", "exit 0")
	writeStub("codex", "echo 'boom' >&2; exit 1")
	t.Setenv("PATH", binDir)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("YUTU_CREDENTIAL", "")
	t.Setenv("YUTU_TOKEN", "")
	t.Chdir(t.TempDir())

	t.Run("mixed success, failure, missing binary, and unsupported agent", func(t *testing.T) {
		c := newSetupCmd()
		var outBuf, errBuf bytes.Buffer
		c.SetOut(&outBuf)
		c.SetErr(&errBuf)
		c.SetArgs([]string{"-a", "claude,codex,pi,bogus"})

		err := c.Execute()
		if err == nil {
			t.Fatal("Execute() error = nil, want aggregated errors")
		}
		out := outBuf.String()
		for _, want := range []string{"Setup claude... Done", "Setup codex... Failed: boom", "Setup pi... Failed: not found on PATH"} {
			if !strings.Contains(out, want) {
				t.Errorf("stdout missing %q:\n%s", want, out)
			}
		}
		if !strings.Contains(errBuf.String(), `unsupported Agent "bogus"`) {
			t.Errorf("stderr = %q, want unsupported Agent error", errBuf.String())
		}
	})
}
