// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package utils

import (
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
	type args struct {
		file string
	}
	tests := []struct {
		name string
		args args
		want string
	}{
		{
			name: "with extension",
			args: args{file: "example.txt"},
			want: "example",
		},
		{
			name: "without extension",
			args: args{file: "example"},
			want: "example",
		},
		{
			name: "with path",
			args: args{file: "/foo/bar/example.txt"},
			want: "example",
		},
		{
			name: "double extension",
			args: args{file: "archive.tar.gz"},
			want: "archive.tar",
		},
	}
	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := GetFileName(tt.args.file); got != tt.want {
					t.Errorf("GetFileName() = %v, want %v", got, tt.want)
				}
			},
		)
	}
}

func TestIsJson(t *testing.T) {
	type args struct {
		s string
	}
	tests := []struct {
		name string
		args args
		want bool
	}{
		{
			name: "valid json",
			args: args{s: `{"key": "value"}`},
			want: true,
		},
		{
			name: "invalid json",
			args: args{s: `{"key": "value"`},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := IsJson(tt.args.s); got != tt.want {
					t.Errorf("IsJson() = %v, want %v", got, tt.want)
				}
			},
		)
	}
}

func TestIsInteractive(t *testing.T) {
	devNull, _ := os.Open(os.DevNull)
	t.Cleanup(func() { _ = devNull.Close() })

	tests := []struct {
		name   string
		writer io.Writer
		ci     string
		want   bool
	}{
		{
			name:   "bytes.Buffer is non-interactive",
			writer: &bytes.Buffer{},
			want:   false,
		},
		{
			name:   "os.File without TTY is non-interactive",
			writer: devNull,
			want:   false,
		},
		{
			name:   "CI env forces non-interactive",
			writer: os.Stdout,
			ci:     "true",
			want:   false,
		},
	}
	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if tt.ci != "" {
					t.Setenv("CI", tt.ci)
				}
				if got := IsInteractive(tt.writer); got != tt.want {
					t.Errorf("IsInteractive() = %v, want %v", got, tt.want)
				}
			},
		)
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
			name:        "nil data interactive",
			data:        nil,
			interactive: true,
			wantWriter:  "null\n",
		},
		{
			name:        "nil data non-interactive",
			data:        nil,
			interactive: false,
			wantWriter:  "null\n",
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
		t.Run(
			tt.name, func(t *testing.T) {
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
				if tt.wantErr {
					return
				}
				if gotWriter := buf.String(); gotWriter != tt.wantWriter {
					t.Errorf("PrintJSON() = %v, want %v", gotWriter, tt.wantWriter)
				}
			},
		)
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
			name:       "nil data",
			data:       nil,
			wantWriter: "null\n\n",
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
		t.Run(
			tt.name, func(t *testing.T) {
				var buf bytes.Buffer
				w := tt.writer
				if w == nil {
					w = &buf
				}
				err := PrintYAML(tt.data, w)
				if (err != nil) != tt.wantErr {
					t.Fatalf("PrintYAML() error = %v, wantErr %v", err, tt.wantErr)
				}
				if tt.wantErr {
					return
				}
				if gotWriter := buf.String(); gotWriter != tt.wantWriter {
					t.Errorf("PrintYAML() = %v, want %v", gotWriter, tt.wantWriter)
				}
			},
		)
	}
}

func TestOptIfChanged(t *testing.T) {
	t.Run(
		"applies changed flag and ignores unchanged flag", func(t *testing.T) {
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
		},
	)

	t.Run(
		"panics on unknown flag", func(t *testing.T) {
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
		},
	)
}

func TestExtractHl(t *testing.T) {
	type args struct {
		uri string
	}
	tests := []struct {
		name string
		args args
		want string
	}{
		{
			name: "valid language uri with hl",
			args: args{uri: "i18n://language/zh-CN"},
			want: "zh-CN",
		},
		{
			name: "valid region uri with hl",
			args: args{uri: "i18n://region/zh-CN"},
			want: "zh-CN",
		},
		{
			name: "valid language uri without hl",
			args: args{uri: "i18n://language/"},
			want: "",
		},
		{
			name: "valid region uri without hl",
			args: args{uri: "i18n://region/"},
			want: "",
		},
		{
			name: "invalid uri",
			args: args{uri: "i18n://invalid/zh-CN"},
			want: "",
		},
		{
			name: "empty uri",
			args: args{uri: ""},
			want: "",
		},
	}
	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := ExtractHl(tt.args.uri); got != tt.want {
					t.Errorf("ExtractHl() = %v, want %v", got, tt.want)
				}
			},
		)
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
	if s1 == "" {
		t.Error("RandomStage() returned empty string")
	}
	if s1 == s2 {
		t.Error("RandomStage() returned same value twice")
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
		{
			name:    "yes flag bypasses prompt",
			yes:     true,
			wantErr: nil,
		},
		{
			name:        "non-interactive without yes flag",
			yes:         false,
			interactive: false,
			wantErr:     ErrNotConfirmed,
		},
		{
			name:        "interactive confirm with y",
			yes:         false,
			interactive: true,
			input:       "y\n",
			wantErr:     nil,
		},
		{
			name:        "interactive confirm with Y",
			yes:         false,
			interactive: true,
			input:       "Y\n",
			wantErr:     nil,
		},
		{
			name:        "interactive deny with n",
			yes:         false,
			interactive: true,
			input:       "n\n",
			wantErr:     ErrNotConfirmed,
		},
		{
			name:        "interactive deny with empty",
			yes:         false,
			interactive: true,
			input:       "\n",
			wantErr:     ErrNotConfirmed,
		},
		{
			name:        "interactive deny with EOF",
			yes:         false,
			interactive: true,
			input:       "",
			wantErr:     ErrNotConfirmed,
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				orig := IsInteractive
				IsInteractive = func(any) bool { return tt.interactive }
				t.Cleanup(func() { IsInteractive = orig })

				cmd := &cobra.Command{Use: "test"}

				var errBuf bytes.Buffer
				cmd.SetErr(&errBuf)
				cmd.SetIn(strings.NewReader(tt.input))

				err := ConfirmPreRun(cmd, tt.yes, "Would do something")
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("ConfirmPreRun() error = %v, want %v", err, tt.wantErr)
				}
			},
		)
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
		{"tab quoted", []string{"a\tb"}, "\"a\tb\""},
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
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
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
		c.Flags().String("credential", "client_secret.json", "")
		if changed {
			_ = c.Flags().Set("credential", val)
		}
		return c
	}

	t.Run("prefers ConfigDir over CWD and falls back to CWD", func(t *testing.T) {
		xdg := t.TempDir()
		cwdDir := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", xdg)
		t.Setenv("YUTU_CREDENTIAL", "")
		t.Chdir(cwdDir)

		cfgDir := filepath.Join(xdg, "yutu")
		wantCfg := filepath.Join(cfgDir, "client_secret.json")
		got, err := ResolveCredential(newCmd("", false), "credential", "YUTU_CREDENTIAL", "client_secret.json")
		if err != nil || got != wantCfg {
			t.Fatalf("neither exists: got (%q, %v), want (%q, nil)", got, err, wantCfg)
		}

		cwdFile := filepath.Join(cwdDir, "client_secret.json")
		if err := os.WriteFile(cwdFile, []byte(`{}`), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err = ResolveCredential(newCmd("", false), "credential", "YUTU_CREDENTIAL", "client_secret.json")
		if err != nil || got != cwdFile {
			t.Fatalf("only CWD: got (%q, %v), want (%q, nil)", got, err, cwdFile)
		}

		if err := os.MkdirAll(cfgDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(wantCfg, []byte(`{}`), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err = ResolveCredential(newCmd("", false), "credential", "YUTU_CREDENTIAL", "client_secret.json")
		if err != nil || got != wantCfg {
			t.Fatalf("both exist: got (%q, %v), want (%q, nil)", got, err, wantCfg)
		}
	})

	t.Run("inline JSON and base64 JSON stay intact; non-JSON base64-like path becomes abs", func(t *testing.T) {
		rawJSON := `{"client_id":"test"}`
		b64JSON := base64.StdEncoding.EncodeToString([]byte(rawJSON))

		got, err := ResolveCredential(newCmd(rawJSON, true), "credential", "YUTU_CREDENTIAL", rawJSON)
		if err != nil || got != rawJSON {
			t.Fatalf("inline JSON: got (%q, %v), want (%q, nil)", got, err, rawJSON)
		}

		got, err = ResolveCredential(newCmd(b64JSON, true), "credential", "YUTU_CREDENTIAL", b64JSON)
		if err != nil || got != b64JSON {
			t.Fatalf("base64 JSON: got (%q, %v), want (%q, nil)", got, err, b64JSON)
		}

		// "cred/abc" is valid base64 (len 8) but not JSON; must resolve as a file path.
		got, err = ResolveCredential(newCmd("cred/abc", true), "credential", "YUTU_CREDENTIAL", "cred/abc")
		wantAbs, _ := filepath.Abs("cred/abc")
		if err != nil || got != wantAbs {
			t.Fatalf("base64-like path: got (%q, %v), want (%q, nil)", got, err, wantAbs)
		}

		rawTok := "ya29.pre-obtained-token"
		got, err = ResolveCredential(newCmd(rawTok, true), "credential", "YUTU_CREDENTIAL", rawTok)
		if err != nil || got != rawTok {
			t.Fatalf("raw access token: got (%q, %v), want (%q, nil)", got, err, rawTok)
		}
	})
}
