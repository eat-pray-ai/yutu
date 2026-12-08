// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

const (
	rootShort = "Tiered Git pre-hooks for yutu"
	rootLong  = "Tiered Git pre-hooks based on docs/BEFORE_RELEASE.md."

	preCommitShort = "Run pre-commit hygiene and code generation checks"
	preCommitLong  = "Run fast code hygiene checks: sensitive files, resource registration, code generators, license headers, go.work version sync, go mod tidy, gazelle, go fix -diff, and lint."

	commitMsgShort   = "Validate commit message adheres to Gitmoji convention"
	commitMsgLong    = "Validate that a commit message file, literal text, or HEAD commit message follows the Gitmoji convention."
	commitMsgExample = `  go tool prehooks commit-msg ":sparkles: Add video caption tool"
  go tool prehooks commit-msg .git/COMMIT_EDITMSG`

	prePushShort   = "Run build sync & tests (branch) or pre-release checklist (tag)"
	prePushLong    = "Dispatches to pre-release checklist for tag pushes, or Bazel/Go build sync and test suites for branch pushes."
	prePushExample = `  # Run build sync and test suites before pushing a branch
  go tool prehooks pre-push

  # Run pre-release checks for a tag
  go tool prehooks pre-push v0.5.2 "🛶"`

	allShort = "Run pre-commit, commit-msg, and pre-push in sequence"
	allLong  = "Run pre-commit, commit-msg, branch pre-push, and tag pre-push checks in sequence."

	installShort = "Install git hooks into .git/hooks"
	installLong  = "Install commit-msg, pre-commit, and pre-push shims into the repository's git hooks directory."
)

var errAlreadyReported = errors.New("")

type runner struct {
	repoRoot string
	origDir  string
	stdin    io.Reader
	stdinTTY bool
	stdout   io.Writer
	stderr   io.Writer
}

func newRunner() (*runner, error) {
	origDir, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("get working directory: %w", err)
	}

	root, err := findRepoRoot(origDir)
	if err != nil {
		return nil, err
	}

	stdinTTY := false
	if fi, err := os.Stdin.Stat(); err == nil {
		stdinTTY = (fi.Mode() & os.ModeCharDevice) != 0
	}

	return &runner{
		repoRoot: root,
		origDir:  origDir,
		stdin:    os.Stdin,
		stdinTTY: stdinTTY,
		stdout:   os.Stdout,
		stderr:   os.Stderr,
	}, nil
}

func findRepoRoot(dir string) (string, error) {
	if ws := os.Getenv("BUILD_WORKSPACE_DIRECTORY"); ws != "" {
		return ws, nil
	}
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("locate git repository root: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func newRootCmd(r *runner) *cobra.Command {
	rootCmd := &cobra.Command{
		Use:           "prehooks",
		Short:         rootShort,
		Long:          rootLong,
		SilenceUsage:  true,
		SilenceErrors: true,
		Run: func(c *cobra.Command, _ []string) {
			_ = c.Help()
		},
	}
	rootCmd.SetIn(r.stdin)
	rootCmd.SetOut(r.stdout)
	rootCmd.SetErr(r.stderr)

	rootCmd.AddCommand(
		newPreCommitCmd(r),
		newCommitMsgCmd(r),
		newPrePushCmd(r),
		newAllCmd(r),
		newInstallCmd(r),
	)
	return rootCmd
}

func newPreCommitCmd(r *runner) *cobra.Command {
	return &cobra.Command{
		Use:   "pre-commit",
		Short: preCommitShort,
		Long:  preCommitLong,
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			return r.preCommit()
		},
	}
}

func newCommitMsgCmd(r *runner) *cobra.Command {
	return &cobra.Command{
		Use:     "commit-msg [file|text]",
		Short:   commitMsgShort,
		Long:    commitMsgLong,
		Example: commitMsgExample,
		Args:    cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			msg := ""
			if len(args) > 0 {
				msg = args[0]
			}
			return r.commitMsg(msg)
		},
	}
}

func newPrePushCmd(r *runner) *cobra.Command {
	return &cobra.Command{
		Use:     "pre-push [vX.Y.Z] [msg]",
		Short:   prePushShort,
		Long:    prePushLong,
		Example: prePushExample,
		RunE: func(_ *cobra.Command, args []string) error {
			return r.prePush(args)
		},
	}
}

func newAllCmd(r *runner) *cobra.Command {
	return &cobra.Command{
		Use:   "all [vX.Y.Z] [msg]",
		Short: allShort,
		Long:  allLong,
		Args:  cobra.MaximumNArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			if err := r.preCommit(); err != nil {
				return err
			}
			if err := r.commitMsg(""); err != nil {
				return err
			}
			if err := r.prePushBranch(); err != nil {
				return err
			}
			tagName, tagMsg := "", ""
			if len(args) > 0 {
				tagName = args[0]
			}
			if len(args) > 1 {
				tagMsg = args[1]
			}
			return r.prePushTag(tagName, tagMsg)
		},
	}
}

func newInstallCmd(r *runner) *cobra.Command {
	return &cobra.Command{
		Use:   "install",
		Short: installShort,
		Long:  installLong,
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			return r.installHooks()
		},
	}
}

func (r *runner) path(elems ...string) string {
	parts := make([]string, 0, len(elems)+1)
	parts = append(parts, r.repoRoot)
	parts = append(parts, elems...)
	return filepath.Join(parts...)
}

func (r *runner) info(format string, args ...any) {
	_, _ = fmt.Fprintf(r.stdout, "\033[1;34m[INFO]\033[0m "+format+"\n", args...)
}

func (r *runner) success(format string, args ...any) {
	_, _ = fmt.Fprintf(r.stdout, "\033[1;32m[PASS]\033[0m "+format+"\n", args...)
}

func (r *runner) warn(format string, args ...any) {
	_, _ = fmt.Fprintf(r.stdout, "\033[1;33m[WARN]\033[0m "+format+"\n", args...)
}

func (r *runner) fail(format string, args ...any) {
	_, _ = fmt.Fprintf(r.stdout, "\033[1;31m[FAIL]\033[0m "+format+"\n", args...)
}

func (r *runner) command(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Dir = r.repoRoot
	return cmd
}

func (r *runner) output(name string, args ...string) (string, error) {
	var stdout bytes.Buffer
	cmd := r.command(name, args...)
	cmd.Stdout = &stdout
	err := cmd.Run()
	return stdout.String(), err
}

func (r *runner) runStreamed(name string, args ...string) error {
	cmd := r.command(name, args...)
	cmd.Stdout = r.stdout
	cmd.Stderr = r.stderr
	return cmd.Run()
}

func (r *runner) runQuiet(name string, args ...string) error {
	tmpFile, err := os.CreateTemp("", "yutu-prehooks-*.log")
	if err != nil {
		return fmt.Errorf("create temp log file: %w", err)
	}
	tmpPath := tmpFile.Name()

	cmd := r.command(name, args...)
	cmd.Stdout = tmpFile
	cmd.Stderr = tmpFile
	runErr := cmd.Run()
	_ = tmpFile.Close()

	if runErr != nil {
		cmdStr := strings.Join(append([]string{name}, args...), " ")
		r.fail("Command failed: %s", cmdStr)
		return fmt.Errorf("see log: %s", tmpPath)
	}

	_ = os.Remove(tmpPath)
	return nil
}

func (r *runner) runStep(label, name string, args ...string) error {
	r.info("Running %s...", label)
	if err := r.runQuiet(name, args...); err != nil {
		return err
	}
	r.success("%s passed.", label)
	return nil
}

func main() {
	r, err := newRunner()
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "\033[1;31m[FAIL]\033[0m %v\n", err)
		os.Exit(1)
	}

	rootCmd := newRootCmd(r)
	if cmd, err := rootCmd.ExecuteC(); err != nil {
		if !errors.Is(err, errAlreadyReported) {
			r.fail("%v", err)
		}
		if cmd != nil && cmd.HasSubCommands() {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Run '%s -h' to see usage.\n", cmd.CommandPath())
		}
		os.Exit(1)
	}
}
