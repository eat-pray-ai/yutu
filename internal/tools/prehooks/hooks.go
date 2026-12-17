// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	resourceRegistry = "cmd/resources/resources.go"
	registryImport   = "github.com/eat-pray-ai/yutu/cmd/resources"
	cmdImportPrefix  = "github.com/eat-pray-ai/yutu/cmd/"
)

var (
	sensitiveFiles    = []string{"client_secret.json", "youtube.token.json", ".env", ".env.local"}
	resourceConsumers = []string{"main.go", "internal/tools/skillgen/main.go", "internal/tools/cmdtestgen/main.go"}
	docFiles          = []string{"README.md", "README_zh.md", "docs/FEATURES.md", "server.json"}
	nonResourcePkgs   = map[string]bool{
		"agent":  true,
		"auth":   true,
		"common": true,
		"utils":  true,
	}

	reGitmoji          = regexp.MustCompile(`^:[a-z0-9_]+:[[:space:]]+.+`)
	reResourceTrigger  = regexp.MustCompile(`^(pkg/|cmd/|main\.go|internal/tools/)`)
	reLicenseExclude   = regexp.MustCompile(`(\.json$|\.md$|\.yml$|\.yaml$|\.bazel$|^\.idea/)`)
	reGoVersionTrigger = regexp.MustCompile(`(^go\.work$|(^|/)go\.mod$)`)
	reGoTrigger        = regexp.MustCompile(`(\.go$|^go\.(mod|sum)$)`)
	reTagPrefix        = regexp.MustCompile(`^v[0-9]+`)
	reSemVerTag        = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(-[a-zA-Z0-9.]+)?$`)
	rePushGoOrBuild    = regexp.MustCompile(`(\.go$|\.bazel$|^go\.(mod|sum)$)`)
	rePushCmdOrPkg     = regexp.MustCompile(`^(cmd/|pkg/|main\.go|scripts/command-test\.sh|^go\.(mod|sum)$)`)
)

func isGitmoji(msg string) bool {
	return reGitmoji.MatchString(msg)
}

func matchesAny(files []string, re *regexp.Regexp) bool {
	return slices.ContainsFunc(files, re.MatchString)
}

func splitLines(s string) []string {
	var lines []string
	for line := range strings.SplitSeq(s, "\n") {
		line = strings.TrimRight(line, "\r")
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func parseGitStatusPorcelain(out string) []string {
	var files []string
	for line := range strings.SplitSeq(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if len(line) < 4 {
			continue
		}
		path := line[3:]
		if _, after, ok := strings.Cut(path, " -> "); ok {
			path = after
		}
		path = strings.Trim(path, `"`)
		if path != "" {
			files = append(files, path)
		}
	}
	return files
}

func parseGoWorkVersion(content string) (string, error) {
	for line := range strings.SplitSeq(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "go" {
			return fields[1], nil
		}
	}
	return "", errors.New("no go directive found in go.work")
}

func parseCommitSubject(content string) string {
	for line := range strings.SplitSeq(content, "\n") {
		line = strings.TrimRight(line, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		return line
	}
	return ""
}

func parseTagFromRefs(r io.Reader) string {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 0 {
			continue
		}
		if tag, ok := strings.CutPrefix(fields[0], "refs/tags/"); ok && tag != "" {
			return tag
		}
	}
	return ""
}

func (r *runner) changedFiles() []string {
	if out, err := r.output("git", "diff", "--cached", "--name-only"); err == nil {
		if files := splitLines(out); len(files) > 0 {
			return files
		}
	}
	if out, err := r.output("git", "diff", "--name-only", "HEAD"); err == nil {
		return splitLines(out)
	}
	if out, err := r.output("git", "status", "--porcelain"); err == nil {
		return parseGitStatusPorcelain(out)
	}
	return nil
}

// Tier 1: pre-commit
// Ref: docs/BEFORE_RELEASE.md (Section 1: Code & Resource Registration, License, Lint)
// Less overlap: Fast code hygiene and generation checks. Does not run heavy tests.
func (r *runner) preCommit() error {
	r.info("Tier 1: Running pre-commit hygiene & code generation checks...")

	changed := r.changedFiles()

	r.info("Checking for sensitive files in git staging area...")
	for _, file := range sensitiveFiles {
		if slices.Contains(changed, file) {
			return fmt.Errorf("attempting to stage sensitive file '%s'; unstage it before committing", file)
		}
	}
	r.success("No sensitive files detected in staging area.")

	if matchesAny(changed, reResourceTrigger) {
		if err := r.verifyResourceRegistration(); err != nil {
			return err
		}

		r.info("Running code generators (skillgen & cmdtestgen)...")
		if err := r.runStreamed("go", "run", "./internal/tools/skillgen"); err != nil {
			return fmt.Errorf("run skillgen: %w", err)
		}
		if err := r.runStreamed("go", "run", "./internal/tools/cmdtestgen"); err != nil {
			return fmt.Errorf("run cmdtestgen: %w", err)
		}

		if err := r.command("git", "diff", "--quiet", "skills/", "pkg/agent/", "scripts/command-test.sh").Run(); err != nil {
			return errors.New("code generators produced unstaged changes; please stage them before committing")
		}
		r.success("Generated skills and smoke tests are up to date.")
	}

	if err := r.applyLicenseHeaders(changed); err != nil {
		return err
	}

	if matchesAny(changed, reGoVersionTrigger) {
		if err := r.syncGoWorkVersion(); err != nil {
			return err
		}
	}

	if matchesAny(changed, reGoTrigger) {
		if err := r.checkGoFmt(); err != nil {
			return err
		}

		r.info("Checking go mod tidy...")
		if err := r.runStreamed("go", "mod", "tidy"); err != nil {
			return fmt.Errorf("run go mod tidy: %w", err)
		}
		if err := r.command("git", "diff", "--exit-code", "go.mod", "go.sum").Run(); err != nil {
			return errors.New("go.mod or go.sum has uncommitted modifications after 'go mod tidy'")
		}
		r.success("Go module dependencies are clean and tidy.")

		if _, err := exec.LookPath("bazel"); err == nil {
			r.info("Running gazelle...")
			if err := r.runQuiet("bazel", "run", "//:gazelle"); err != nil {
				return err
			}
			if err := r.command("git", "diff", "--quiet", "--", "*BUILD.bazel").Run(); err != nil {
				return errors.New("gazelle updated BUILD.bazel files; please stage them before committing")
			}
			r.success("Gazelle BUILD.bazel files are up to date.")
		} else {
			r.warn("'bazel' not found in PATH; skipping gazelle check.")
		}

		if err := r.runStep("go fix -diff", "go", "fix", "-diff", "./..."); err != nil {
			return err
		}

		if _, err := exec.LookPath("golangci-lint"); err == nil {
			if err := r.runStep("golangci-lint", "golangci-lint", "run"); err != nil {
				return err
			}
		} else {
			r.warn("'golangci-lint' not found in PATH; running 'go vet ./...' as fallback.")
			if err := r.runStep("go vet", "go", "vet", "./..."); err != nil {
				return err
			}
		}
	}

	return nil
}

func (r *runner) verifyResourceRegistration() error {
	r.info("Verifying resource registration...")

	registryData, err := os.ReadFile(r.path(resourceRegistry))
	if err != nil {
		return fmt.Errorf("read %s: %w", resourceRegistry, err)
	}
	registryContent := string(registryData)

	entries, err := os.ReadDir(r.path("pkg"))
	if err != nil {
		return fmt.Errorf("read pkg directory: %w", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pkgName := entry.Name()
		if nonResourcePkgs[pkgName] {
			continue
		}
		importPath := cmdImportPrefix + pkgName
		if !strings.Contains(registryContent, importPath) {
			return fmt.Errorf(
				"resource '%s' is missing registration '%s' in %s (see docs/BEFORE_RELEASE.md Section 1)",
				pkgName, importPath, resourceRegistry,
			)
		}
	}

	for _, target := range resourceConsumers {
		data, err := os.ReadFile(r.path(target))
		if err != nil {
			return fmt.Errorf("read %s: %w", target, err)
		}
		if !strings.Contains(string(data), registryImport) {
			return fmt.Errorf(
				"resource registry '%s' is missing from %s (see docs/BEFORE_RELEASE.md Section 1)",
				registryImport, target,
			)
		}
	}

	r.success("All resource packages are properly registered.")
	return nil
}

func (r *runner) applyLicenseHeaders(changed []string) error {
	if _, err := exec.LookPath("addlicense"); err != nil {
		r.warn("'addlicense' not found in PATH; skipping license header check.")
		return nil
	}

	var filesToLicense []string
	for _, f := range changed {
		if reLicenseExclude.MatchString(f) {
			continue
		}
		info, err := os.Stat(r.path(f))
		if err != nil || info.IsDir() {
			continue
		}
		filesToLicense = append(filesToLicense, f)
	}
	if len(filesToLicense) == 0 {
		return nil
	}

	r.info("Applying license headers to changed files...")
	args := []string{
		"-c", "eat-pray-ai & OpenWaygate",
		"-f", "LICENSE",
		"-s=only",
		"-y", strconv.Itoa(time.Now().Year()),
	}
	args = append(args, filesToLicense...)
	if err := r.runStreamed("addlicense", args...); err != nil {
		return fmt.Errorf("run addlicense: %w", err)
	}
	r.success("License headers applied.")
	return nil
}

func (r *runner) syncGoWorkVersion() error {
	r.info("Syncing Go version from go.work...")
	data, err := os.ReadFile(r.path("go.work"))
	if err != nil {
		return fmt.Errorf("read go.work: %w", err)
	}
	goVer, err := parseGoWorkVersion(string(data))
	if err != nil {
		return err
	}

	var mods []string
	for _, mod := range []string{"go.mod", "gui/go.mod"} {
		if _, err := os.Stat(r.path(mod)); err == nil {
			if err := r.runStreamed("go", "mod", "edit", "-go="+goVer, mod); err != nil {
				return fmt.Errorf("sync %s to Go %s: %w", mod, goVer, err)
			}
			mods = append(mods, mod)
		}
	}
	if len(mods) > 0 {
		args := append([]string{"diff", "--exit-code", "--"}, mods...)
		if err := r.command("git", args...).Run(); err != nil {
			return fmt.Errorf(
				"go.mod files were out of sync with go.work (%s); please stage the updated go.mod files",
				goVer,
			)
		}
	}
	r.success("Go version (%s) is in sync across workspace modules.", goVer)
	return nil
}

func (r *runner) checkGoFmt() error {
	r.info("Running go fmt...")
	var stdout bytes.Buffer
	cmd := r.command("go", "fmt", "./...")
	cmd.Stdout = &stdout
	cmd.Stderr = r.stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("run go fmt: %w", err)
	}
	if formatted := splitLines(stdout.String()); len(formatted) > 0 {
		return fmt.Errorf(
			"go fmt formatted files (%s); please stage them before committing",
			strings.Join(formatted, ", "),
		)
	}
	r.success("Go files are properly formatted.")
	return nil
}

// Tier 2: commit-msg
// Ref: docs/BEFORE_RELEASE.md (Section 4: Gitmoji Commit Messages)
// Less overlap: Only validates the commit message formatting.
func (r *runner) commitMsg(arg string) error {
	r.info("Tier 2: Validating commit message (Gitmoji format)...")

	msg := arg
	if msg != "" {
		if filePath, ok := r.resolveExistingFile(msg); ok {
			data, err := os.ReadFile(filePath)
			if err != nil {
				return fmt.Errorf("read commit message file %s: %w", filePath, err)
			}
			msg = parseCommitSubject(string(data))
		}
	} else if r.command("git", "rev-parse", "--verify", "HEAD").Run() == nil {
		if out, err := r.output("git", "log", "-1", "--pretty=%B"); err == nil {
			if lines := strings.SplitN(out, "\n", 2); len(lines) > 0 {
				msg = strings.TrimRight(lines[0], "\r")
			}
		}
	}

	if msg == "" {
		return errors.New("no commit message provided to validate")
	}

	if !isGitmoji(msg) {
		r.fail("Invalid commit message: '%s'", msg)
		_, _ = io.WriteString(r.stdout, `
Commit messages must follow the Gitmoji convention:
  :<gitmoji>: <Summary>

Examples:
  :sparkles: Add new playlist tool
  :bug: Fix token verifier scope check
  :memo: Update pre-release documentation
  :recycle: Refactor common provider

See docs/BEFORE_RELEASE.md Section 4 and https://gitmoji.dev for details.
`)
		return errAlreadyReported
	}

	r.success("Commit message conforms to Gitmoji convention: '%s'", msg)
	return nil
}

func (r *runner) resolveExistingFile(p string) (string, bool) {
	if filepath.IsAbs(p) {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p, true
		}
		return "", false
	}
	if r.origDir != "" {
		candidate := filepath.Join(r.origDir, p)
		if fi, err := os.Stat(candidate); err == nil && !fi.IsDir() {
			return candidate, true
		}
	}
	candidate := r.path(p)
	if fi, err := os.Stat(candidate); err == nil && !fi.IsDir() {
		return candidate, true
	}
	return "", false
}

// Tier 3: pre-push
// Dispatches to prePushTag for tag pushes, or prePushBranch otherwise.
func (r *runner) prePush(args []string) error {
	target := ""
	if len(args) > 0 {
		target = args[0]
	}

	var pushedTag, fallbackMsg string
	switch {
	case reTagPrefix.MatchString(target):
		pushedTag = target
		if len(args) > 1 {
			fallbackMsg = args[1]
		}
	case target == "tag":
		if len(args) > 1 {
			pushedTag = args[1]
		}
		if len(args) > 2 {
			fallbackMsg = args[2]
		}
	case !r.stdinTTY && r.stdin != nil:
		pushedTag = parseTagFromRefs(r.stdin)
	}

	if pushedTag != "" {
		tagAnnotation := ""
		if out, err := r.output("git", "tag", "-l", "--format=%(contents)", pushedTag); err == nil {
			if lines := strings.SplitN(out, "\n", 2); len(lines) > 0 {
				tagAnnotation = strings.TrimSpace(lines[0])
			}
		}
		if tagAnnotation == "" {
			tagAnnotation = fallbackMsg
		}
		return r.prePushTag(pushedTag, tagAnnotation)
	}

	return r.prePushBranch()
}

// Tier 3a: Branch push (Build System Sync & Tests)
// Ref: docs/BEFORE_RELEASE.md (Section 2: Build System Sync, Section 3: Testing)
// Verifies Bazel/Gazelle module synchronization, unit tests, and smoke tests.
func (r *runner) prePushBranch() error {
	r.info("Tier 3: Running build system synchronization and test suites...")

	var pushDiff []string
	if out, err := r.output("git", "diff", "--name-only", "origin/main...HEAD"); err == nil {
		pushDiff = splitLines(out)
	}
	if len(pushDiff) == 0 {
		if out, err := r.output("git", "diff", "--name-only", "HEAD~1"); err == nil {
			pushDiff = splitLines(out)
		}
	}

	_, bazelErr := exec.LookPath("bazel")
	hasBazel := bazelErr == nil
	hasGoOrBuild := matchesAny(pushDiff, rePushGoOrBuild)
	hasCmdOrPkg := matchesAny(pushDiff, rePushCmdOrPkg)

	if !hasGoOrBuild && !hasCmdOrPkg {
		r.info("No Go code or build definitions modified in pushed commits; skipping tests.")
		return nil
	}

	if hasGoOrBuild {
		if hasBazel {
			r.info("Syncing Bazel and Gazelle build definitions...")
			if err := r.runQuiet("bazel", "run", "@rules_go//go", "--", "mod", "tidy", "-v"); err != nil {
				return err
			}
			if err := r.runQuiet("bazel", "run", "//:gazelle"); err != nil {
				return err
			}
			if err := r.runQuiet("bazel", "mod", "tidy"); err != nil {
				return err
			}

			if err := r.command("git", "diff", "--exit-code", "--", "*BUILD.bazel", "MODULE.bazel.lock").Run(); err != nil {
				return errors.New("bazel build definitions changed after sync; please commit generated build files before pushing")
			}
			r.success("Bazel modules and Gazelle build files are in sync.")

			if err := r.runStep("Bazel test suite", "bazel", "test", "//..."); err != nil {
				return err
			}
		} else {
			r.warn("'bazel' not found in PATH; falling back to 'go test ./...'.")
			if err := r.runStep("Go unit tests", "go", "test", "./..."); err != nil {
				return err
			}
		}
	}

	if hasCmdOrPkg {
		if err := r.runStep("CLI smoke tests", r.path("scripts", "command-test.sh")); err != nil {
			return err
		}
	}

	return nil
}

// Tier 3b: Tag push (Pre-Release Checklist)
// Ref: docs/BEFORE_RELEASE.md (Section 4: Docs & Metadata, Section 5: Working Tree & Release Tag)
// Verifies repository state, tag format, main branch sync, and commit history.
func (r *runner) prePushTag(tagName, tagMsg string) error {
	r.info("Checking pre-release readiness checklist...")

	if tagName != "" {
		r.info("Validating tag name format: %s", tagName)
		if !reSemVerTag.MatchString(tagName) {
			return fmt.Errorf(
				"release tag '%s' must follow SemVer and start with 'v' (e.g. v1.0.0, v0.5.2-beta1)",
				tagName,
			)
		}
		r.success("Tag name '%s' is valid.", tagName)

		if tagMsg != "" {
			r.success("Tag message provided: '%s'", tagMsg)
		}
	}

	r.info("Checking git working directory cleanliness...")
	statusOut, err := r.output("git", "status", "--porcelain")
	if err != nil {
		return fmt.Errorf("run git status: %w", err)
	}
	if strings.TrimSpace(statusOut) != "" {
		return errors.New("working directory has unstaged or untracked changes; ensure 'git status' is completely clean before release")
	}
	r.success("Working directory is completely clean.")

	r.info("Verifying sensitive files are not tracked in git...")
	lsArgs := append([]string{"ls-files"}, sensitiveFiles...)
	if tracked, err := r.output("git", lsArgs...); err == nil && strings.TrimSpace(tracked) != "" {
		return errors.New("sensitive file(s) are tracked by git")
	}
	r.success("No sensitive files are tracked.")

	branchOut, err := r.output("git", "branch", "--show-current")
	if err != nil {
		return fmt.Errorf("detect current git branch: %w", err)
	}
	currentBranch := strings.TrimSpace(branchOut)
	if currentBranch != "main" {
		return fmt.Errorf("releases must be tagged from the 'main' branch (currently on '%s')", currentBranch)
	}

	r.info("Verifying sync with origin/main...")
	if err := r.command("git", "fetch", "origin", "main").Run(); err != nil {
		r.warn("Could not fetch from origin. Check network connection.")
	}
	if r.command("git", "rev-parse", "--verify", "origin/main").Run() == nil {
		if countsOut, err := r.output("git", "rev-list", "--left-right", "--count", "HEAD...origin/main"); err == nil {
			fields := strings.Fields(countsOut)
			if len(fields) == 2 {
				ahead, _ := strconv.Atoi(fields[0])
				behind, _ := strconv.Atoi(fields[1])
				switch {
				case behind > 0:
					return fmt.Errorf(
						"local branch 'main' is behind origin/main by %d commit(s); please run 'git pull origin main'",
						behind,
					)
				case ahead > 0:
					r.warn("Local branch 'main' is ahead of origin/main by %d commit(s). Remember to push your commits.", ahead)
				default:
					r.success("Branch 'main' is synchronized with origin/main.")
				}
			}
		}
	}

	r.info("Verifying documentation and metadata files...")
	for _, doc := range docFiles {
		fi, err := os.Stat(r.path(doc))
		if err != nil || fi.IsDir() {
			return fmt.Errorf("missing expected documentation or metadata file: %s", doc)
		}
	}
	r.success("Documentation and metadata files verified.")

	if lastTagOut, err := r.output("git", "describe", "--tags", "--abbrev=0"); err == nil {
		if lastTag := strings.TrimSpace(lastTagOut); lastTag != "" {
			r.info("Checking commit messages since %s...", lastTag)
			invalidCommits := 0
			if logOut, err := r.output("git", "log", lastTag+"..HEAD", "--oneline"); err == nil {
				for _, line := range splitLines(logOut) {
					hash, subject, ok := strings.Cut(line, " ")
					if !ok {
						continue
					}
					if !isGitmoji(subject) {
						r.warn("Commit %s does not follow gitmoji: '%s'", hash, subject)
						invalidCommits++
					}
				}
			}
			if invalidCommits == 0 {
				r.success("All commits since %s adhere to Gitmoji conventions.", lastTag)
			} else {
				r.warn("%d commit(s) do not start with a Gitmoji.", invalidCommits)
			}
		}
	}

	r.success("Pre-release checklist verified. Ready for tagging and release!")
	return nil
}

// Hook Installation Helper
func (r *runner) installHooks() error {
	hooksDir := r.path(".git", "hooks")
	if out, err := r.output("git", "rev-parse", "--git-path", "hooks"); err == nil {
		if p := strings.TrimSpace(out); p != "" {
			if filepath.IsAbs(p) {
				hooksDir = p
			} else {
				hooksDir = r.path(p)
			}
		}
	}

	fi, err := os.Stat(hooksDir)
	if err != nil || !fi.IsDir() {
		return fmt.Errorf("directory '%s' not found; run this from within the git repository", hooksDir)
	}

	r.info("Installing git hooks into %s...", hooksDir)

	const hookScript = `#!/usr/bin/env bash
exec go tool prehooks "$(basename "$0")" "$@"
`
	for _, hook := range []string{"commit-msg", "pre-commit", "pre-push"} {
		hookPath := filepath.Join(hooksDir, hook)
		if err := os.WriteFile(hookPath, []byte(hookScript), 0o755); err != nil {
			return fmt.Errorf("write %s: %w", hookPath, err)
		}
	}

	r.success("Git hooks installed: commit-msg, pre-commit, pre-push.")
	return nil
}
