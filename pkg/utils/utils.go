// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"bufio"
	"crypto/rand"
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"unicode"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"golang.org/x/term"

	"gopkg.in/yaml.v3"
)

var IsInteractive = func(v any) bool {
	if os.Getenv("CI") != "" {
		return false
	}
	if f, ok := v.(*os.File); ok {
		return term.IsTerminal(int(f.Fd()))
	}
	return false
}

func PrintJSON(data any, writer io.Writer) (err error) {
	var marshalled []byte
	if IsInteractive(writer) {
		marshalled, err = json.Marshal(data, jsontext.WithIndent("  "))
	} else {
		marshalled, err = json.Marshal(data)
	}
	if err != nil {
		return fmt.Errorf("marshal JSON: %w", err)
	}
	_, err = fmt.Fprintln(writer, string(marshalled))
	return err
}

func PrintYAML(data any, writer io.Writer) (err error) {
	defer func() {
		if r := recover(); r != nil {
			// yaml.v3 may panic for unsupported values (for example, functions).
			// Preserve this as an ordinary error for CLI callers.
			err = fmt.Errorf("marshal YAML: %v", r)
		}
	}()
	marshalled, err := yaml.Marshal(data)
	if err != nil {
		return fmt.Errorf("marshal YAML: %w", err)
	}
	_, err = fmt.Fprintln(writer, string(marshalled))
	return err
}

func RandomStage() (string, error) {
	b := make([]byte, 128)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate random state: %w", err)
	}
	state := base64.URLEncoding.EncodeToString(b)
	return state, nil
}

func GetFileName(file string) string {
	base := filepath.Base(file)
	fileName := base[:len(base)-len(filepath.Ext(base))]
	return fileName
}

func OptIfChanged[R any, T any, Opt ~func(*R)](
	f *pflag.FlagSet, name string, val T, fn func(T) Opt,
) Opt {
	flag := f.Lookup(name)
	if flag == nil {
		panic(fmt.Sprintf("unknown flag %q on command %q", name, f.Name()))
	}
	if flag.Changed {
		return fn(val)
	}
	return func(*R) {}
}

func ResolveFSPath(rootDir, raw string) (absPath, relPath string) {
	absPath, _ = filepath.Abs(raw)
	relPath, _ = filepath.Rel(rootDir, absPath)
	return absPath, strings.ReplaceAll(relPath, `\`, `/`)
}

func DecodeInlineJSON(raw string) (string, error) {
	if b, err := base64.StdEncoding.DecodeString(raw); err == nil && jsontext.Value(b).IsValid() {
		return string(b), nil
	}
	if jsontext.Value(raw).IsValid() {
		return raw, nil
	}
	return "", errors.New("invalid inline JSON or base64 JSON")
}

func ConfigDir() string {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(filepath.Clean(xdg), "yutu")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".config", "yutu")
	}
	return "."
}

func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".yutu-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}

	cleanup = false
	return nil
}

func ResolveCredential(c *cobra.Command, flag, env, value string) (string, error) {
	if !c.Flags().Changed(flag) {
		if envVal := os.Getenv(env); envVal != "" {
			value = envVal
		} else if value != "" {
			cfgPath := filepath.Join(ConfigDir(), value)
			if info, err := os.Stat(cfgPath); err == nil && !info.IsDir() {
				return cfgPath, nil
			}
			if abs, err := filepath.Abs(value); err == nil {
				if info, err := os.Stat(abs); err == nil && !info.IsDir() {
					return abs, nil
				}
			}
			return cfgPath, nil
		}
	}
	if strings.TrimSpace(value) == "" {
		return "", nil
	}
	if _, err := DecodeInlineJSON(value); err == nil {
		return value, nil
	}
	if _, err := os.Stat(value); err == nil || strings.HasSuffix(value, ".json") || strings.ContainsAny(value, `/\`) {
		return filepath.Abs(value)
	}
	return value, nil
}

func ExtractHl(uri string) string {
	pattern := `i18n://(?:language|region)/([^/]+)`
	matches := regexp.MustCompile(pattern).FindStringSubmatch(uri)
	if len(matches) > 1 {
		return matches[1]
	}
	return ""
}

var ErrNotConfirmed = errors.New("operation not confirmed (pass confirm: true or rerun with --yes)")

func ConfirmPreRun(c *cobra.Command, yes bool, msg string) error {
	if yes {
		return nil
	}

	if !IsInteractive(c.InOrStdin()) {
		_, _ = fmt.Fprintln(c.ErrOrStderr(), msg)
		return ErrNotConfirmed
	}

	_, _ = fmt.Fprintf(c.ErrOrStderr(), "%s [y/N] ", msg)

	scanner := bufio.NewScanner(c.InOrStdin())
	if !scanner.Scan() {
		return ErrNotConfirmed
	}
	answer := strings.TrimSpace(scanner.Text())
	if answer != "y" && answer != "Y" {
		return ErrNotConfirmed
	}
	return nil
}

// JoinKeywords builds YouTube's space-separated keywords string,
// quoting keywords that contain whitespace.
func JoinKeywords(keywords []string) string {
	quoted := slices.Clone(keywords)
	for i, k := range quoted {
		if strings.ContainsFunc(k, unicode.IsSpace) {
			quoted[i] = `"` + k + `"`
		}
	}
	return strings.Join(quoted, " ")
}

func IsRemoteOrHeadless() bool {
	if os.Getenv("SSH_CONNECTION") != "" ||
		os.Getenv("SSH_TTY") != "" ||
		os.Getenv("SSH_CLIENT") != "" {
		return true
	}
	return runtime.GOOS == "linux" &&
		os.Getenv("DISPLAY") == "" &&
		os.Getenv("WAYLAND_DISPLAY") == ""
}

func Prompt(scanner *bufio.Scanner, out io.Writer, label string) (string, error) {
	_, _ = fmt.Fprint(out, label)
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return "", err
		}
		return "", io.EOF
	}
	return strings.TrimSpace(scanner.Text()), nil
}

func PromptYesNo(scanner *bufio.Scanner, out io.Writer, question string, defaultYes bool) (bool, error) {
	hint := "[y/N]"
	if defaultYes {
		hint = "[Y/n]"
	}
	for {
		ans, err := Prompt(scanner, out, fmt.Sprintf("%s %s: ", question, hint))
		if err != nil {
			return false, err
		}
		switch strings.ToLower(ans) {
		case "":
			return defaultYes, nil
		case "y", "yes":
			return true, nil
		case "n", "no":
			return false, nil
		default:
			_, _ = fmt.Fprintln(out, "Please answer 'y' or 'n'.")
		}
	}
}
