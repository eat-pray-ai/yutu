// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func initTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	runGit := func(args ...string) {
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

	runGit("init", "-b", "main")
	runGit("config", "user.name", "Test")
	runGit("config", "user.email", "test@example.com")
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
		msg  string
		want bool
	}{
		{":sparkles: Add new playlist tool", true},
		{":bug: Fix token verifier scope check", true},
		{":rocket:   Multiple spaces", true},
		{":100: Full coverage", true},
		{":white_check_mark: Add tests", true},
		{"Add new playlist tool", false},
		{":sparkles:", false},
		{":sparkles: ", false},
		{":Sparkles: Uppercase not allowed", false},
		{"", false},
	}

	for _, tt := range tests {
		if got := isGitmoji(tt.msg); got != tt.want {
			t.Errorf("isGitmoji(%q) = %v, want %v", tt.msg, got, tt.want)
		}
	}
}

func TestParseCommitSubject(t *testing.T) {
	content := `
# Please enter the commit message
   # indented comment

:sparkles: Migrate pre-hooks to Go

Body line here.
`
	if got := parseCommitSubject(content); got != ":sparkles: Migrate pre-hooks to Go" {
		t.Errorf("parseCommitSubject() = %q, want %q", got, ":sparkles: Migrate pre-hooks to Go")
	}

	if got := parseCommitSubject("# only comments\n\n"); got != "" {
		t.Errorf("parseCommitSubject(comments only) = %q, want empty", got)
	}
}

func TestParseGoWorkVersion(t *testing.T) {
	ver, err := parseGoWorkVersion("go 1.27.4\n\nuse .\n")
	if err != nil {
		t.Fatalf("parseGoWorkVersion() unexpected error: %v", err)
	}
	if ver != "1.27.4" {
		t.Errorf("parseGoWorkVersion() = %q, want %q", ver, "1.27.4")
	}

	if _, err := parseGoWorkVersion("use .\n"); err == nil {
		t.Errorf("parseGoWorkVersion() expected error when go directive missing")
	}
}

func TestParseGitStatusPorcelain(t *testing.T) {
	out := " M cmd/root.go\n?? newfile.go\nR  old.go -> renamed.go\nA  \"quoted path.go\"\n"
	got := parseGitStatusPorcelain(out)
	want := []string{"cmd/root.go", "newfile.go", "renamed.go", "quoted path.go"}
	if len(got) != len(want) {
		t.Fatalf("parseGitStatusPorcelain() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("parseGitStatusPorcelain()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestParseTagFromRefs(t *testing.T) {
	input := "refs/heads/main 1111 refs/heads/main 2222\nrefs/tags/v0.5.2 3333 refs/tags/v0.5.2 0000\n"
	if got := parseTagFromRefs(strings.NewReader(input)); got != "v0.5.2" {
		t.Errorf("parseTagFromRefs() = %q, want %q", got, "v0.5.2")
	}

	branchOnly := "refs/heads/main 1111 refs/heads/main 2222\n"
	if got := parseTagFromRefs(strings.NewReader(branchOnly)); got != "" {
		t.Errorf("parseTagFromRefs(branchOnly) = %q, want empty", got)
	}
}

func TestSemVerTag(t *testing.T) {
	tests := []struct {
		tag  string
		want bool
	}{
		{"v1.0.0", true},
		{"v0.5.2-beta1", true},
		{"v0.5.2-rc.1", true},
		{"0.5.2", false},
		{"v1.0", false},
		{"v1.0.0-bad_tag", false},
	}

	for _, tt := range tests {
		if got := reSemVerTag.MatchString(tt.tag); got != tt.want {
			t.Errorf("reSemVerTag.MatchString(%q) = %v, want %v", tt.tag, got, tt.want)
		}
	}
}

func TestCommitMsg(t *testing.T) {
	dir := initTestRepo(t)
	r, buf := newTestRunner(dir)

	if err := r.commitMsg(":sparkles: Valid commit"); err != nil {
		t.Fatalf("commitMsg(valid) failed: %v\n%s", err, buf.String())
	}

	buf.Reset()
	if err := r.commitMsg("Invalid commit"); err == nil {
		t.Fatalf("commitMsg(invalid) expected error")
	}
	if !strings.Contains(buf.String(), "Invalid commit message") {
		t.Errorf("expected error message in output, got: %s", buf.String())
	}

	msgFile := filepath.Join(dir, "COMMIT_EDITMSG")
	if err := os.WriteFile(msgFile, []byte("# comment\n\n:bug: Fix issue\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	if err := r.commitMsg(msgFile); err != nil {
		t.Fatalf("commitMsg(file) failed: %v\n%s", err, buf.String())
	}
}

func TestPreCommitSensitiveFile(t *testing.T) {
	dir := initTestRepo(t)
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("SECRET=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("git", "add", ".env")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git add failed: %v\n%s", err, out)
	}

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
	for _, args := range [][]string{
		{"add", "."},
		{"commit", "-m", ":tada: Initial commit"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}

	if err := r.prePushTag("v1.0.0", ":bookmark: v1.0.0"); err != nil {
		t.Fatalf("prePushTag(v1.0.0) unexpected error: %v", err)
	}
}

func TestRootCmdHelpAndUnknown(t *testing.T) {
	dir := t.TempDir()
	r, buf := newTestRunner(dir)

	cmd := newRootCmd(r)
	cmd.SetArgs([]string{"help"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute(help) unexpected error: %v", err)
	}
	if !strings.Contains(buf.String(), "Tiered Git pre-hooks") {
		t.Errorf("expected usage text, got: %s", buf.String())
	}

	buf.Reset()
	cmd = newRootCmd(r)
	cmd.SetArgs([]string{"unknown-hook"})
	err := cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "unknown command") {
		t.Fatalf("Execute(unknown-hook) expected unknown command error, got: %v", err)
	}
}
