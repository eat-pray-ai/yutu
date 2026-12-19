// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func TestGetFileName(t *testing.T) {
	tests := []struct {
		name string
		file string
		want string
	}{
		{"with extension", "example.txt", "example"},
		{"without extension", "example", "example"},
		{"with path", "/foo/bar/example.txt", "example"},
		{"double extension", "archive.tar.gz", "archive.tar"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := GetFileName(tt.file); got != tt.want {
				t.Errorf("GetFileName() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsInteractive(t *testing.T) {
	devNull, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = devNull.Close() })

	tests := []struct {
		name   string
		writer io.Writer
		ci     string
		want   bool
	}{
		{"bytes.Buffer is non-interactive", &bytes.Buffer{}, "", false},
		{"os.File without TTY is non-interactive", devNull, "", false},
		{"CI env forces non-interactive", os.Stdout, "true", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("CI", tt.ci)
			if got := IsInteractive(tt.writer); got != tt.want {
				t.Errorf("IsInteractive() = %v, want %v", got, tt.want)
			}
		})
	}
}

type errWriter struct{}

func (errWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}

func TestPrintJSON(t *testing.T) {
	tests := []struct {
		name        string
		data        any
		interactive bool
		writer      io.Writer
		wantWriter  string
		wantErr     bool
	}{
		{
			name:        "interactive indented json",
			data:        map[string]string{"key": "value"},
			interactive: true,
			wantWriter:  "{\n  \"key\": \"value\"\n}\n",
		},
		{
			name:        "non-interactive compact json",
			data:        map[string]string{"key": "value"},
			interactive: false,
			wantWriter:  "{\"key\":\"value\"}\n",
		},
		{
			name:    "marshal error",
			data:    func() {},
			wantErr: true,
		},
		{
			name:    "write error",
			data:    map[string]string{"key": "value"},
			writer:  errWriter{},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			orig := IsInteractive
			IsInteractive = func(any) bool { return tt.interactive }
			t.Cleanup(func() { IsInteractive = orig })

			var buf bytes.Buffer
			w := tt.writer
			if w == nil {
				w = &buf
			}
			err := PrintJSON(tt.data, w)
			if (err != nil) != tt.wantErr {
				t.Fatalf("PrintJSON() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && buf.String() != tt.wantWriter {
				t.Errorf("PrintJSON() = %q, want %q", buf.String(), tt.wantWriter)
			}
		})
	}
}

func TestPrintYAML(t *testing.T) {
	tests := []struct {
		name       string
		data       any
		writer     io.Writer
		wantWriter string
		wantErr    bool
	}{
		{
			name:       "simple yaml",
			data:       map[string]string{"key": "value"},
			wantWriter: "key: value\n\n",
		},
		{
			name:    "marshal error",
			data:    func() {},
			wantErr: true,
		},
		{
			name:    "write error",
			data:    map[string]string{"key": "value"},
			writer:  errWriter{},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			w := tt.writer
			if w == nil {
				w = &buf
			}
			err := PrintYAML(tt.data, w)
			if (err != nil) != tt.wantErr {
				t.Fatalf("PrintYAML() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && buf.String() != tt.wantWriter {
				t.Errorf("PrintYAML() = %q, want %q", buf.String(), tt.wantWriter)
			}
		})
	}
}

func TestOptIfChanged(t *testing.T) {
	t.Run("applies changed flag and ignores unchanged flag", func(t *testing.T) {
		type target struct {
			desc *string
			tags []string
		}
		type opt func(*target)

		withDesc := func(v *string) opt {
			return func(t *target) { t.desc = v }
		}
		withTags := func(v []string) opt {
			return func(t *target) { t.tags = v }
		}

		flags := pflag.NewFlagSet("opt", pflag.ContinueOnError)
		var desc string
		var tags []string
		flags.StringVar(&desc, "description", "default", "")
		flags.StringSliceVar(&tags, "tags", nil, "")

		if err := flags.Parse([]string{"--description", ""}); err != nil {
			t.Fatal(err)
		}

		var got target
		OptIfChanged(flags, "description", &desc, withDesc)(&got)
		OptIfChanged(flags, "tags", tags, withTags)(&got)

		if got.desc == nil || *got.desc != "" {
			t.Errorf("changed flag should apply option: desc=%v", got.desc)
		}
		if got.tags != nil {
			t.Errorf("unchanged flag should be a no-op: tags=%#v", got.tags)
		}
	})

	t.Run("panics on unknown flag", func(t *testing.T) {
		type target struct{}
		type opt func(*target)

		flags := pflag.NewFlagSet("opt", pflag.ContinueOnError)

		defer func() {
			r := recover()
			if r == nil {
				t.Fatal("expected panic for unknown flag name, got nil")
			}
			msg, _ := r.(string)
			if !strings.Contains(msg, `"nonexistent"`) || !strings.Contains(msg, `"opt"`) {
				t.Errorf("panic message = %q, want flag name and command name", msg)
			}
		}()

		OptIfChanged(flags, "nonexistent", "", func(string) opt {
			return func(*target) {}
		})
	})
}

func TestExtractHl(t *testing.T) {
	tests := []struct {
		name string
		uri  string
		want string
	}{
		{"valid language uri", "i18n://language/zh-CN", "zh-CN"},
		{"valid region uri", "i18n://region/zh-CN", "zh-CN"},
		{"missing hl segment", "i18n://language/", ""},
		{"invalid uri", "i18n://invalid/zh-CN", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ExtractHl(tt.uri); got != tt.want {
				t.Errorf("ExtractHl() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRandomStage(t *testing.T) {
	s1, err := RandomStage()
	if err != nil {
		t.Fatalf("RandomStage() error = %v", err)
	}
	s2, err := RandomStage()
	if err != nil {
		t.Fatalf("RandomStage() error = %v", err)
	}
	if s1 == "" || s1 == s2 {
		t.Errorf("RandomStage() produced invalid values: %q, %q", s1, s2)
	}
}

func TestConfirmPreRun(t *testing.T) {
	tests := []struct {
		name        string
		yes         bool
		input       string
		interactive bool
		wantErr     error
	}{
		{"yes flag bypasses prompt", true, "", false, nil},
		{"non-interactive without yes flag", false, "", false, ErrNotConfirmed},
		{"interactive confirm with y", false, "y\n", true, nil},
		{"interactive confirm with Y", false, "Y\n", true, nil},
		{"interactive deny with n", false, "n\n", true, ErrNotConfirmed},
		{"interactive deny with EOF", false, "", true, ErrNotConfirmed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			orig := IsInteractive
			IsInteractive = func(any) bool { return tt.interactive }
			t.Cleanup(func() { IsInteractive = orig })

			cmd := &cobra.Command{Use: "test"}
			cmd.SetErr(&bytes.Buffer{})
			cmd.SetIn(strings.NewReader(tt.input))

			if err := ConfirmPreRun(cmd, tt.yes, "Would do something"); !errors.Is(err, tt.wantErr) {
				t.Errorf("ConfirmPreRun() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestJoinKeywords(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		want string
	}{
		{"nil", nil, ""},
		{"single", []string{"MCP"}, "MCP"},
		{"multi-word quoted", []string{"AI agents", "MCP"}, `"AI agents" MCP`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := slices.Clone(tt.in)
			if got := JoinKeywords(tt.in); got != tt.want {
				t.Errorf("JoinKeywords() = %q, want %q", got, tt.want)
			}
			if !slices.Equal(in, tt.in) {
				t.Errorf("input mutated: %v", tt.in)
			}
		})
	}
}

func TestResolveFSPath(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)
	wantAbs := filepath.Join(cwd, "sub", "client_secret.json")

	gotAbs, gotRel := ResolveFSPath(cwd, filepath.Join("sub", "client_secret.json"))
	if gotAbs != wantAbs {
		t.Errorf("absPath = %q, want %q", gotAbs, wantAbs)
	}
	if gotRel != "sub/client_secret.json" {
		t.Errorf("relPath = %q, want %q", gotRel, "sub/client_secret.json")
	}
}

func TestDecodeInlineJSON(t *testing.T) {
	rawJSON := `{"client_id":"test"}`
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{name: "base64", in: base64.StdEncoding.EncodeToString([]byte(rawJSON)), want: rawJSON},
		{name: "json", in: rawJSON, want: rawJSON},
		{name: "invalid", in: "not-valid-json-or-b64!", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := DecodeInlineJSON(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("DecodeInlineJSON() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("DecodeInlineJSON() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestResolveCredential(t *testing.T) {
	newCmd := func(val string, changed bool) *cobra.Command {
		c := &cobra.Command{}
		c.Flags().String("client", "client_secret.json", "")
		if changed {
			_ = c.Flags().Set("client", val)
		}
		return c
	}

	t.Run("prefers ConfigDir over CWD and falls back to CWD", func(t *testing.T) {
		xdg := t.TempDir()
		cwdDir := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", xdg)
		t.Setenv("YUTU_CLIENT", "")
		t.Chdir(cwdDir)

		cfgDir := filepath.Join(xdg, "yutu")
		wantCfg := filepath.Join(cfgDir, "client_secret.json")
		got, err := ResolveCredential(newCmd("", false), "client", "YUTU_CLIENT", "client_secret.json")
		if err != nil || got != wantCfg {
			t.Fatalf("neither exists: got (%q, %v), want (%q, nil)", got, err, wantCfg)
		}

		cwdFile := filepath.Join(cwdDir, "client_secret.json")
		if err := os.WriteFile(cwdFile, []byte(`{}`), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err = ResolveCredential(newCmd("", false), "client", "YUTU_CLIENT", "client_secret.json")
		if err != nil || got != cwdFile {
			t.Fatalf("only CWD: got (%q, %v), want (%q, nil)", got, err, cwdFile)
		}

		if err := os.MkdirAll(cfgDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(wantCfg, []byte(`{}`), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err = ResolveCredential(newCmd("", false), "client", "YUTU_CLIENT", "client_secret.json")
		if err != nil || got != wantCfg {
			t.Fatalf("both exist: got (%q, %v), want (%q, nil)", got, err, wantCfg)
		}
	})

	t.Run("explicit value handling", func(t *testing.T) {
		workDir := t.TempDir()
		t.Chdir(workDir)
		rawJSON := `{"client_id":"test"}`
		rawTok := "ya29.pre-obtained-token"

		for _, tt := range []struct {
			name string
			in   string
			want string
		}{
			{"inline JSON", rawJSON, rawJSON},
			{"base64-like path resolves to abs", "cred/abc", filepath.Join(workDir, "cred", "abc")},
			{"raw access token", rawTok, rawTok},
		} {
			t.Run(tt.name, func(t *testing.T) {
				got, err := ResolveCredential(newCmd(tt.in, true), "client", "YUTU_CLIENT", tt.in)
				if err != nil || got != tt.want {
					t.Fatalf("ResolveCredential(%q) = (%q, %v), want (%q, nil)", tt.in, got, err, tt.want)
				}
			})
		}
	})
}

func TestIsRemoteOrHeadless(t *testing.T) {
	tests := []struct {
		name    string
		sshConn string
		display string
		wayland string
		want    bool
	}{
		{name: "SSH session", sshConn: "1.2.3.4 1234 5.6.7.8 22", display: ":0", want: true},
		{name: "desktop DISPLAY present", display: ":0", want: false},
		{name: "desktop WAYLAND_DISPLAY present", wayland: "wayland-0", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("SSH_CONNECTION", tt.sshConn)
			t.Setenv("SSH_TTY", "")
			t.Setenv("SSH_CLIENT", "")
			t.Setenv("DISPLAY", tt.display)
			t.Setenv("WAYLAND_DISPLAY", tt.wayland)
			if got := IsRemoteOrHeadless(); got != tt.want {
				t.Errorf("IsRemoteOrHeadless() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPrompt(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr error
	}{
		{name: "trims whitespace", input: "  hello  \n", want: "hello"},
		{name: "empty EOF", input: "", wantErr: io.EOF},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			got, err := Prompt(bufio.NewScanner(strings.NewReader(tt.input)), &out, "Name: ")
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Prompt() error = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want || out.String() != "Name: " {
				t.Errorf("Prompt() = (%q, out=%q), want (%q, %q)", got, out.String(), tt.want, "Name: ")
			}
		})
	}
}

func TestPromptYesNo(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		defaultYes bool
		want       bool
	}{
		{"empty uses defaultYes true", "\n", true, true},
		{"empty uses defaultYes false", "\n", false, false},
		{"yes input", "yes\n", false, true},
		{"no input", "N\n", true, false},
		{"retries invalid input", "maybe\ny\n", false, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			got, err := PromptYesNo(bufio.NewScanner(strings.NewReader(tt.input)), &out, "Continue?", tt.defaultYes)
			if err != nil || got != tt.want {
				t.Fatalf("PromptYesNo(%q) = (%v, %v), want (%v, nil)", tt.input, got, err, tt.want)
			}
		})
	}
}
