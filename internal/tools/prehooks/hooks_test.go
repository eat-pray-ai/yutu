// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(
		os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
}

func initTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	runGit(t, dir, "init", "-b", "main")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "config", "user.email", "test@example.com")
	return dir
}

func newTestRunner(dir string) (*runner, *bytes.Buffer) {
	var buf bytes.Buffer
	return &runner{
		repoRoot: dir,
		origDir:  dir,
		stdin:    strings.NewReader(""),
		stdinTTY: true,
		stdout:   &buf,
		stderr:   &buf,
	}, &buf
}

func TestIsGitmoji(t *testing.T) {
	tests := []struct {
		name string
		msg  string
		want bool
	}{
		{"sparkles", ":sparkles: Add new playlist tool", true},
		{"bug", ":bug: Fix token verifier scope check", true},
		{"multiple spaces", ":rocket:   Multiple spaces", true},
		{"digits", ":100: Full coverage", true},
		{"underscores", ":white_check_mark: Add tests", true},
		{"missing gitmoji", "Add new playlist tool", false},
		{"missing subject", ":sparkles:", false},
		{"trailing space only", ":sparkles: ", false},
		{"uppercase not allowed", ":Sparkles: Uppercase not allowed", false},
		{"empty", "", false},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := isGitmoji(tt.msg); got != tt.want {
					t.Errorf("isGitmoji(%q) = %v, want %v", tt.msg, got, tt.want)
				}
			},
		)
	}
}

func TestParseCommitSubject(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{
			name: "skips comments and blank lines",
			content: `
# Please enter the commit message
   # indented comment

:sparkles: Migrate pre-hooks to Go

Body line here.
`,
			want: ":sparkles: Migrate pre-hooks to Go",
		},
		{
			name:    "comments only",
			content: "# only comments\n\n",
			want:    "",
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := parseCommitSubject(tt.content); got != tt.want {
					t.Errorf("parseCommitSubject() = %q, want %q", got, tt.want)
				}
			},
		)
	}
}

func TestParseGoWorkVersion(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
		wantErr bool
	}{
		{
			name:    "valid go.work",
			content: "go 1.27.4\n\nuse .\n",
			want:    "1.27.4",
		},
		{
			name:    "missing go directive",
			content: "use .\n",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				got, err := parseGoWorkVersion(tt.content)
				if (err != nil) != tt.wantErr {
					t.Fatalf("parseGoWorkVersion() error = %v, wantErr %v", err, tt.wantErr)
				}
				if got != tt.want {
					t.Errorf("parseGoWorkVersion() = %q, want %q", got, tt.want)
				}
			},
		)
	}
}

func TestParseGitStatusPorcelain(t *testing.T) {
	out := " M cmd/root.go\n?? newfile.go\nR  old.go -> renamed.go\nA  \"quoted path.go\"\n"
	got := parseGitStatusPorcelain(out)
	want := []string{"cmd/root.go", "newfile.go", "renamed.go", "quoted path.go"}
	if !slices.Equal(got, want) {
		t.Errorf("parseGitStatusPorcelain() = %v, want %v", got, want)
	}
}

func TestParseTagFromRefs(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "contains tag ref",
			input: "refs/heads/main 1111 refs/heads/main 2222\nrefs/tags/v0.5.2 3333 refs/tags/v0.5.2 0000\n",
			want:  "v0.5.2",
		},
		{
			name:  "branch only",
			input: "refs/heads/main 1111 refs/heads/main 2222\n",
			want:  "",
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := parseTagFromRefs(strings.NewReader(tt.input)); got != tt.want {
					t.Errorf("parseTagFromRefs() = %q, want %q", got, tt.want)
				}
			},
		)
	}
}

func TestSemVerTag(t *testing.T) {
	tests := []struct {
		name string
		tag  string
		want bool
	}{
		{"release", "v1.0.0", true},
		{"beta", "v0.5.2-beta1", true},
		{"rc with dot", "v0.5.2-rc.1", true},
		{"missing v prefix", "0.5.2", false},
		{"missing patch", "v1.0", false},
		{"invalid underscore", "v1.0.0-bad_tag", false},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := reSemVerTag.MatchString(tt.tag); got != tt.want {
					t.Errorf("reSemVerTag.MatchString(%q) = %v, want %v", tt.tag, got, tt.want)
				}
			},
		)
	}
}

func TestCommitMsg(t *testing.T) {
	dir := initTestRepo(t)
	msgFile := filepath.Join(dir, "COMMIT_EDITMSG")
	if err := os.WriteFile(msgFile, []byte("# comment\n\n:bug: Fix issue\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name        string
		input       string
		wantErr     bool
		wantOutSub  string
	}{
		{
			name:  "valid inline message",
			input: ":sparkles: Valid commit",
		},
		{
			name:       "invalid inline message",
			input:      "Invalid commit",
			wantErr:    true,
			wantOutSub: "Invalid commit message",
		},
		{
			name:  "valid message from file",
			input: msgFile,
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				r, buf := newTestRunner(dir)
				err := r.commitMsg(tt.input)
				if (err != nil) != tt.wantErr {
					t.Fatalf("commitMsg(%q) error = %v, wantErr %v\n%s", tt.input, err, tt.wantErr, buf.String())
				}
				if tt.wantOutSub != "" && !strings.Contains(buf.String(), tt.wantOutSub) {
					t.Errorf("commitMsg(%q) output = %q, want substring %q", tt.input, buf.String(), tt.wantOutSub)
				}
			},
		)
	}
}

func TestPreCommitSensitiveFile(t *testing.T) {
	dir := initTestRepo(t)
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("SECRET=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", ".env")

	r, _ := newTestRunner(dir)
	err := r.preCommit()
	if err == nil || !strings.Contains(err.Error(), ".env") {
		t.Fatalf("preCommit() expected sensitive file error for .env, got: %v", err)
	}
}

func TestVerifyResourceRegistration(t *testing.T) {
	dir := t.TempDir()
	mustWrite := func(rel, content string) {
		t.Helper()
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.MkdirAll(filepath.Join(dir, "pkg", "video"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "pkg", "common"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite("cmd/resources/resources.go", `import _ "github.com/eat-pray-ai/yutu/cmd/video"`)
	for _, consumer := range resourceConsumers {
		mustWrite(consumer, `import _ "github.com/eat-pray-ai/yutu/cmd/resources"`)
	}

	r, _ := newTestRunner(dir)
	if err := r.verifyResourceRegistration(); err != nil {
		t.Fatalf("verifyResourceRegistration() unexpected error: %v", err)
	}

	if err := os.MkdirAll(filepath.Join(dir, "pkg", "playlist"), 0o755); err != nil {
		t.Fatal(err)
	}
	err := r.verifyResourceRegistration()
	if err == nil || !strings.Contains(err.Error(), "playlist") {
		t.Fatalf("verifyResourceRegistration() expected missing playlist error, got: %v", err)
	}
}

func TestInstallHooks(t *testing.T) {
	dir := initTestRepo(t)
	r, buf := newTestRunner(dir)

	if err := r.installHooks(); err != nil {
		t.Fatalf("installHooks() failed: %v\n%s", err, buf.String())
	}

	for _, hook := range []string{"commit-msg", "pre-commit", "pre-push"} {
		hookPath := filepath.Join(dir, ".git", "hooks", hook)
		info, err := os.Stat(hookPath)
		if err != nil {
			t.Fatalf("expected hook %s to exist: %v", hook, err)
		}
		if info.Mode()&0o111 == 0 {
			t.Errorf("hook %s is not executable: mode %v", hook, info.Mode())
		}
		data, err := os.ReadFile(hookPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), "go tool prehooks") {
			t.Errorf("hook %s missing go tool invocation: %s", hook, data)
		}
	}
}

func TestPrePushTagValidation(t *testing.T) {
	dir := initTestRepo(t)
	r, _ := newTestRunner(dir)

	if err := r.prePushTag("bad-tag", ""); err == nil || !strings.Contains(err.Error(), "SemVer") {
		t.Fatalf("prePushTag(bad-tag) expected SemVer error, got: %v", err)
	}

	// Create clean commit with all required docs.
	for _, doc := range docFiles {
		full := filepath.Join(dir, doc)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("ok\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", ":tada: Initial commit")

	if err := r.prePushTag("v1.0.0", ":bookmark: v1.0.0"); err != nil {
		t.Fatalf("prePushTag(v1.0.0) unexpected error: %v", err)
	}
}

func TestRootCmd(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantErrSub string
		wantOutSub string
	}{
		{
			name:       "help command",
			args:       []string{"help"},
			wantOutSub: "Tiered Git pre-hooks",
		},
		{
			name:       "unknown command",
			args:       []string{"unknown-hook"},
			wantErrSub: "unknown command",
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				r, buf := newTestRunner(t.TempDir())
				cmd := newRootCmd(r)
				cmd.SetArgs(tt.args)
				err := cmd.Execute()
				if tt.wantErrSub != "" {
					if err == nil || !strings.Contains(err.Error(), tt.wantErrSub) {
						t.Fatalf("Execute(%v) error = %v, want substring %q", tt.args, err, tt.wantErrSub)
					}
					return
				}
				if err != nil {
					t.Fatalf("Execute(%v) unexpected error: %v", tt.args, err)
				}
				if tt.wantOutSub != "" && !strings.Contains(buf.String(), tt.wantOutSub) {
					t.Errorf("Execute(%v) output = %q, want substring %q", tt.args, buf.String(), tt.wantOutSub)
				}
			},
		)
	}
}
