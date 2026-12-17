// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestMain(m *testing.M) {
	keyring.MockInit()
	os.Exit(m.Run())
}

func setupCryptoEnv(t *testing.T) string {
	t.Helper()
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	return xdg
}

func TestConfigDir(t *testing.T) {
	t.Run("XDG_CONFIG_HOME override", func(t *testing.T) {
		xdg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", xdg)

		want := filepath.Join(xdg, "yutu")
		if got := ConfigDir(); got != want {
			t.Errorf("ConfigDir() = %q, want %q", got, want)
		}
	})

	t.Run("defaults to ~/.config/yutu", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", "")
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)

		want := filepath.Join(home, ".config", "yutu")
		if got := ConfigDir(); got != want {
			t.Errorf("ConfigDir() = %q, want %q", got, want)
		}
	})
}

func TestWriteFileAtomic(t *testing.T) {
	t.Run("creates parent dirs and writes with 0600", func(t *testing.T) {
		target := filepath.Join(t.TempDir(), "nested", "yutu", "youtube.token.json")
		payload := []byte(`{"access_token":"atomic-token"}`)

		if err := WriteFileAtomic(target, payload, 0o600); err != nil {
			t.Fatalf("WriteFileAtomic() error = %v", err)
		}

		got, err := os.ReadFile(target)
		if err != nil {
			t.Fatalf("ReadFile() error = %v", err)
		}
		if string(got) != string(payload) {
			t.Errorf("file content = %q, want %q", got, payload)
		}

		if runtime.GOOS != "windows" {
			info, err := os.Stat(target)
			if err != nil {
				t.Fatalf("Stat(file) error = %v", err)
			}
			if perm := info.Mode().Perm(); perm != 0o600 {
				t.Errorf("file perm = %04o, want 0600", perm)
			}

			dirInfo, err := os.Stat(filepath.Dir(target))
			if err != nil {
				t.Fatalf("Stat(dir) error = %v", err)
			}
			if perm := dirInfo.Mode().Perm(); perm != 0o700 {
				t.Errorf("dir perm = %04o, want 0700", perm)
			}
		}

		entries, err := os.ReadDir(filepath.Dir(target))
		if err != nil {
			t.Fatalf("ReadDir() error = %v", err)
		}
		if len(entries) != 1 || entries[0].Name() != "youtube.token.json" {
			t.Errorf("unexpected leftover files in dir: %v", entries)
		}
	})

	t.Run("concurrent writes never corrupt file", func(t *testing.T) {
		target := filepath.Join(t.TempDir(), "youtube.token.json")
		const workers = 16

		var wg sync.WaitGroup
		errs := make(chan error, workers)
		for i := range workers {
			wg.Go(func() {
				payload := map[string]string{
					"access_token": fmt.Sprintf("token-%02d-%s", i, strings.Repeat("x", 128)),
				}
				data, err := json.Marshal(payload)
				if err != nil {
					errs <- err
					return
				}
				if err := WriteFileAtomic(target, data, 0o600); err != nil {
					errs <- err
				}
			})
		}
		wg.Wait()
		close(errs)

		for err := range errs {
			t.Fatalf("concurrent WriteFileAtomic() error = %v", err)
		}

		data, err := os.ReadFile(target)
		if err != nil {
			t.Fatalf("ReadFile() error = %v", err)
		}
		var got map[string]string
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatalf("final file is corrupted JSON: %v (content: %q)", err, data)
		}
		if !strings.HasPrefix(got["access_token"], "token-") {
			t.Errorf("unexpected access_token = %q", got["access_token"])
		}

		entries, err := os.ReadDir(filepath.Dir(target))
		if err != nil {
			t.Fatalf("ReadDir() error = %v", err)
		}
		if len(entries) != 1 {
			t.Errorf("expected 1 file after concurrent writes, got %d", len(entries))
		}
	})
}

func TestEncryptDecrypt(t *testing.T) {
	t.Run("keyring backend", func(t *testing.T) {
		setupCryptoEnv(t)

		if got := KeyBackend(); got != "none" {
			t.Fatalf("KeyBackend() before encrypt = %q, want none", got)
		}

		plain := []byte(`{"access_token":"secret-token","refresh_token":"refresh-xyz"}`)
		enc, err := Encrypt(plain)
		if err != nil {
			t.Fatalf("Encrypt() error = %v", err)
		}
		if !IsEncrypted(enc) {
			t.Fatal("IsEncrypted(enc) = false, want true")
		}
		if bytes.Contains(enc, []byte("secret-token")) {
			t.Fatal("encrypted output contains plaintext secret")
		}
		if got := KeyBackend(); got != "keyring" {
			t.Errorf("KeyBackend() = %q, want keyring", got)
		}

		got, err := Decrypt(enc)
		if err != nil {
			t.Fatalf("Decrypt() error = %v", err)
		}
		if !bytes.Equal(got, plain) {
			t.Errorf("Decrypt() = %q, want %q", got, plain)
		}

		if err := DeleteKey(); err != nil {
			t.Fatalf("DeleteKey() error = %v", err)
		}
		if got := KeyBackend(); got != "none" {
			t.Errorf("KeyBackend() after delete = %q, want none", got)
		}
	})

	t.Run("file fallback when keyring unavailable", func(t *testing.T) {
		xdg := setupCryptoEnv(t)
		keyring.MockInitWithError(errors.New("keyring unavailable"))

		plain := []byte(`{"access_token":"headless-token"}`)
		enc, err := Encrypt(plain)
		if err != nil {
			t.Fatalf("Encrypt() error = %v", err)
		}
		if got := KeyBackend(); got != "file" {
			t.Errorf("KeyBackend() = %q, want file", got)
		}

		keyPath := filepath.Join(xdg, "yutu", keyFileName)
		info, err := os.Stat(keyPath)
		if err != nil {
			t.Fatalf("Stat(%q) error = %v", keyPath, err)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
			t.Errorf("key file perm = %04o, want 0600", info.Mode().Perm())
		}

		got, err := Decrypt(enc)
		if err != nil {
			t.Fatalf("Decrypt() error = %v", err)
		}
		if !bytes.Equal(got, plain) {
			t.Errorf("Decrypt() = %q, want %q", got, plain)
		}

		if err := DeleteKey(); err != nil {
			t.Fatalf("DeleteKey() error = %v", err)
		}
		if _, err := os.Stat(keyPath); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("expected key file to be removed, stat err = %v", err)
		}
	})

	t.Run("plaintext passthrough", func(t *testing.T) {
		plain := []byte(`{"access_token":"legacy-plain"}`)
		got, err := Decrypt(plain)
		if err != nil {
			t.Fatalf("Decrypt(plain) error = %v", err)
		}
		if !bytes.Equal(got, plain) {
			t.Errorf("Decrypt(plain) = %q, want %q", got, plain)
		}
	})

	t.Run("tampered ciphertext", func(t *testing.T) {
		setupCryptoEnv(t)
		enc, err := Encrypt([]byte(`{"access_token":"secret"}`))
		if err != nil {
			t.Fatalf("Encrypt() error = %v", err)
		}
		enc[len(enc)-1] ^= 0xff
		if _, err := Decrypt(enc); err == nil {
			t.Fatal("Decrypt(tampered) error = nil, want non-nil")
		}
	})

	t.Run("truncated ciphertext", func(t *testing.T) {
		setupCryptoEnv(t)
		if _, err := Encrypt([]byte(`{}`)); err != nil {
			t.Fatalf("Encrypt() error = %v", err)
		}
		if _, err := Decrypt(append([]byte{}, encMagic...)); !errors.Is(err, errInvalidData) {
			t.Errorf("Decrypt(truncated) error = %v, want %v", err, errInvalidData)
		}
	})
}

func TestWriteEncryptedFile(t *testing.T) {
	t.Run("writes encrypted file", func(t *testing.T) {
		setupCryptoEnv(t)

		target := filepath.Join(t.TempDir(), "secret.json")
		plain := []byte(`{"client_id":"test"}`)
		if err := WriteEncryptedFile(target, plain, 0o600); err != nil {
			t.Fatalf("WriteEncryptedFile() error = %v", err)
		}

		raw, err := os.ReadFile(target)
		if err != nil {
			t.Fatalf("ReadFile() error = %v", err)
		}
		if !IsEncrypted(raw) {
			t.Fatal("expected file to be encrypted")
		}
		got, err := Decrypt(raw)
		if err != nil {
			t.Fatalf("Decrypt() error = %v", err)
		}
		if !bytes.Equal(got, plain) {
			t.Errorf("Decrypt() = %q, want %q", got, plain)
		}
	})

	t.Run("read-only target dir returns error", func(t *testing.T) {
		setupCryptoEnv(t)

		roDir := t.TempDir()
		if err := os.Chmod(roDir, 0o555); err != nil {
			t.Fatalf("Chmod() error = %v", err)
		}
		t.Cleanup(func() { _ = os.Chmod(roDir, 0o755) })

		if err := WriteEncryptedFile(filepath.Join(roDir, "secret.json"), []byte(`{}`), 0o600); err == nil {
			t.Fatal("WriteEncryptedFile() error = nil, want non-nil")
		}
	})
}
