// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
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
	return dir
}

func mustWrite(t *testing.T, dir, rel, content string) string {
	t.Helper()
	full := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return full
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
		t.Run(tt.name, func(t *testing.T) {
			if got := isGitmoji(tt.msg); got != tt.want {
				t.Errorf("isGitmoji(%q) = %v, want %v", tt.msg, got, tt.want)
			}
		})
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
		t.Run(tt.name, func(t *testing.T) {
			if got := parseCommitSubject(tt.content); got != tt.want {
				t.Errorf("parseCommitSubject() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseGoWorkVersion(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
		wantErr bool
	}{
		{name: "valid go.work", content: "go 1.27.4\n\nuse .\n", want: "1.27.4"},
		{name: "missing go directive", content: "use .\n", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseGoWorkVersion(tt.content)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseGoWorkVersion() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("parseGoWorkVersion() = %q, want %q", got, tt.want)
			}
		})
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
		t.Run(tt.name, func(t *testing.T) {
			if got := parseTagFromRefs(strings.NewReader(tt.input)); got != tt.want {
				t.Errorf("parseTagFromRefs() = %q, want %q", got, tt.want)
			}
		})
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
		t.Run(tt.name, func(t *testing.T) {
			if got := reSemVerTag.MatchString(tt.tag); got != tt.want {
				t.Errorf("reSemVerTag.MatchString(%q) = %v, want %v", tt.tag, got, tt.want)
			}
		})
	}
}

func TestMatchesAny(t *testing.T) {
	re := regexp.MustCompile(`\.go$`)
	if !matchesAny([]string{"README.md", "pkg/video/video.go"}, re) {
		t.Error("matchesAny() = false, want true")
	}
	if matchesAny([]string{"README.md", "docs/HOW_TO_TEST.md"}, re) {
		t.Error("matchesAny() = true, want false")
	}
}

func TestRunner_SyncGoWorkVersion(t *testing.T) {
	dir := initTestRepo(t)
	mustWrite(t, dir, "go.work", "go 1.24.0\n\nuse .\n")
	mustWrite(t, dir, "go.mod", "module example.com/test\n\ngo 1.24.0\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", ":tada: init")

	r, _ := newTestRunner(dir)
	t.Run("in sync", func(t *testing.T) {
		if err := r.syncGoWorkVersion(); err != nil {
			t.Fatalf("syncGoWorkVersion() unexpected error: %v", err)
		}
	})

	t.Run("out of sync", func(t *testing.T) {
		mustWrite(t, dir, "go.work", "go 1.25.0\n\nuse .\n")
		if err := r.syncGoWorkVersion(); err == nil || !strings.Contains(err.Error(), "out of sync") {
			t.Fatalf("syncGoWorkVersion() error = %v, want out of sync error", err)
		}
	})
}

func TestRunner_CheckGoFmt(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, dir, "go.mod", "module example.com/test\n\ngo 1.24.0\n")
	mustWrite(t, dir, "main.go", "package main\n\nfunc main() {}\n")

	r, _ := newTestRunner(dir)
	t.Run("already formatted", func(t *testing.T) {
		if err := r.checkGoFmt(); err != nil {
			t.Fatalf("checkGoFmt() unexpected error: %v", err)
		}
	})

	t.Run("unformatted file", func(t *testing.T) {
		mustWrite(t, dir, "main.go", "package main\nfunc   main( ){\n}\n")
		err := r.checkGoFmt()
		if err == nil || !strings.Contains(err.Error(), "main.go") {
			t.Fatalf("checkGoFmt() error = %v, want formatted file error mentioning main.go", err)
		}
		if err := r.checkGoFmt(); err != nil {
			t.Fatalf("checkGoFmt() after formatting error = %v", err)
		}
	})
}

func TestRunner_ApplyLicenseHeaders(t *testing.T) {
	t.Run("skips when addlicense not in PATH", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		r, buf := newTestRunner(t.TempDir())
		if err := r.applyLicenseHeaders([]string{"a.go"}); err != nil {
			t.Fatalf("applyLicenseHeaders() error = %v", err)
		}
		if !strings.Contains(buf.String(), "skipping license header check") {
			t.Errorf("output = %q, want skip warning", buf.String())
		}
	})

	t.Run("runs addlicense on non-excluded existing files", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("shell stub requires POSIX")
		}
		binDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(binDir, "addlicense"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", binDir)

		dir := t.TempDir()
		mustWrite(t, dir, "foo.go", "package main\n")
		r, _ := newTestRunner(dir)
		if err := r.applyLicenseHeaders([]string{"foo.go", "BUILD.bazel", "missing.go"}); err != nil {
			t.Fatalf("applyLicenseHeaders() error = %v", err)
		}
		if err := r.applyLicenseHeaders([]string{"BUILD.bazel"}); err != nil {
			t.Fatalf("applyLicenseHeaders(excluded only) error = %v", err)
		}
	})
}

func TestRunner_CommitMsg(t *testing.T) {
	dir := initTestRepo(t)
	msgFile := mustWrite(t, dir, "COMMIT_EDITMSG", "# comment\n\n:bug: Fix issue\n")

	tests := []struct {
		name       string
		input      string
		wantErr    bool
		wantOutSub string
	}{
		{name: "valid inline message", input: ":sparkles: Valid commit"},
		{name: "invalid inline message", input: "Invalid commit", wantErr: true, wantOutSub: "Invalid commit message"},
		{name: "valid message from file", input: msgFile},
		{name: "empty message without commits", input: "", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, buf := newTestRunner(dir)
			err := r.commitMsg(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("commitMsg(%q) error = %v, wantErr %v\n%s", tt.input, err, tt.wantErr, buf.String())
			}
			if tt.wantOutSub != "" && !strings.Contains(buf.String(), tt.wantOutSub) {
				t.Errorf("commitMsg(%q) output = %q, want substring %q", tt.input, buf.String(), tt.wantOutSub)
			}
		})
	}

	t.Run("reads HEAD commit when input is empty", func(t *testing.T) {
		mustWrite(t, dir, "a.txt", "hi\n")
		runGit(t, dir, "add", "a.txt")
		runGit(t, dir, "commit", "-m", ":sparkles: From HEAD")

		r, _ := newTestRunner(dir)
		if err := r.commitMsg(""); err != nil {
			t.Fatalf("commitMsg(\"\") error = %v", err)
		}
	})
}

func TestRunner_PreCommit(t *testing.T) {
	t.Run("rejects staged sensitive file", func(t *testing.T) {
		dir := initTestRepo(t)
		mustWrite(t, dir, ".env", "SECRET=1\n")
		runGit(t, dir, "add", ".env")

		r, _ := newTestRunner(dir)
		if err := r.preCommit(); err == nil || !strings.Contains(err.Error(), ".env") {
			t.Fatalf("preCommit() expected sensitive file error for .env, got: %v", err)
		}
	})
}

func TestRunner_VerifyResourceRegistration(t *testing.T) {
	dir := t.TempDir()
	for _, sub := range []string{"pkg/video", "pkg/common"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite(t, dir, "cmd/resources/resources.go", `import _ "github.com/eat-pray-ai/yutu/cmd/video"`)
	for _, consumer := range resourceConsumers {
		mustWrite(t, dir, consumer, `import _ "github.com/eat-pray-ai/yutu/cmd/resources"`)
	}

	r, _ := newTestRunner(dir)
	t.Run("all resources registered", func(t *testing.T) {
		if err := r.verifyResourceRegistration(); err != nil {
			t.Fatalf("verifyResourceRegistration() unexpected error: %v", err)
		}
	})

	t.Run("detects unregistered resource", func(t *testing.T) {
		if err := os.MkdirAll(filepath.Join(dir, "pkg", "playlist"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := r.verifyResourceRegistration(); err == nil || !strings.Contains(err.Error(), "playlist") {
			t.Fatalf("verifyResourceRegistration() expected missing playlist error, got: %v", err)
		}
	})
}

func TestRunner_InstallHooks(t *testing.T) {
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

func TestRunner_PrePushTag(t *testing.T) {
	dir := initTestRepo(t)
	r, _ := newTestRunner(dir)

	t.Run("rejects invalid SemVer tag", func(t *testing.T) {
		if err := r.prePushTag("bad-tag", ""); err == nil || !strings.Contains(err.Error(), "SemVer") {
			t.Fatalf("prePushTag(bad-tag) expected SemVer error, got: %v", err)
		}
	})

	t.Run("rejects dirty working tree", func(t *testing.T) {
		mustWrite(t, dir, "dirty.txt", "untracked\n")
		t.Cleanup(func() { _ = os.Remove(filepath.Join(dir, "dirty.txt")) })
		if err := r.prePushTag("v1.0.0", ":bookmark: v1.0.0"); err == nil {
			t.Fatal("prePushTag() expected error on dirty working tree, got nil")
		}
	})

	t.Run("rejects missing required docs", func(t *testing.T) {
		if err := r.prePushTag("v1.0.0", ":bookmark: v1.0.0"); err == nil {
			t.Fatal("prePushTag() expected error on missing docs, got nil")
		}
	})

	t.Run("accepts clean repo with required docs", func(t *testing.T) {
		for _, doc := range docFiles {
			mustWrite(t, dir, doc, "ok\n")
		}
		runGit(t, dir, "add", ".")
		runGit(t, dir, "commit", "-m", ":tada: Initial commit")

		if err := r.prePushTag("v1.0.0", ":bookmark: v1.0.0"); err != nil {
			t.Fatalf("prePushTag(v1.0.0) unexpected error: %v", err)
		}
	})
}

func TestRootCmd(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantErrSub string
		wantOutSub string
	}{
		{name: "help command", args: []string{"help"}, wantOutSub: "Tiered Git pre-hooks"},
		{name: "unknown command", args: []string{"unknown-hook"}, wantErrSub: "unknown command"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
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
		})
	}
}
