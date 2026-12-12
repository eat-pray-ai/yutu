// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/zalando/go-keyring"
)

const (
	keyringService = "yutu"
	keyringAccount = "encryption-key"
	keyFileName    = ".key"
	aesKeySize     = 32
)

var (
	encMagic       = []byte("YUTUENC1")
	errInvalidData = errors.New("invalid encrypted data")
	errKeyNotFound = errors.New("encryption key not found")
	keyMu          sync.Mutex
)

func IsEncrypted(data []byte) bool {
	return bytes.HasPrefix(data, encMagic)
}

func Encrypt(plaintext []byte) ([]byte, error) {
	key, _, err := loadOrCreateKey()
	if err != nil {
		return nil, err
	}
	return encryptWithKey(key, plaintext)
}

func Decrypt(data []byte) ([]byte, error) {
	if !IsEncrypted(data) {
		return data, nil
	}
	key, _, err := loadKey()
	if err != nil {
		return nil, err
	}
	return decryptWithKey(key, data)
}

func WriteEncryptedFile(path string, data []byte, perm os.FileMode) error {
	enc, err := Encrypt(data)
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, enc, perm)
}

func KeyBackend() string {
	_, backend, err := loadKey()
	if err != nil {
		return "none"
	}
	return backend
}

func DeleteKey() error {
	keyMu.Lock()
	defer keyMu.Unlock()

	if err := keyring.Delete(keyringService, keyringAccount); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		slog.Debug("keyring delete failed", "error", err)
	}
	if err := os.Remove(keyFilePath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func keyFilePath() string {
	return filepath.Join(ConfigDir(), keyFileName)
}

func loadKey() ([]byte, string, error) {
	if encoded, err := keyring.Get(keyringService, keyringAccount); err == nil {
		if key, decErr := decodeKey(encoded); decErr == nil {
			return key, "keyring", nil
		}
	}
	if data, err := os.ReadFile(keyFilePath()); err == nil {
		if key, decErr := decodeKey(string(data)); decErr == nil {
			return key, "file", nil
		}
	}
	return nil, "", errKeyNotFound
}

func loadOrCreateKey() ([]byte, string, error) {
	keyMu.Lock()
	defer keyMu.Unlock()

	if key, backend, err := loadKey(); err == nil {
		return key, backend, nil
	}

	key := make([]byte, aesKeySize)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, "", fmt.Errorf("generate encryption key: %w", err)
	}
	encoded := base64.StdEncoding.EncodeToString(key)

	if err := keyring.Set(keyringService, keyringAccount, encoded); err == nil {
		return key, "keyring", nil
	} else {
		slog.Debug("OS keyring unavailable, falling back to key file", "error", err)
	}

	if err := WriteFileAtomic(keyFilePath(), []byte(encoded), 0o600); err != nil {
		return nil, "", fmt.Errorf("save fallback key file: %w", err)
	}
	return key, "file", nil
}

func decodeKey(encoded string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil || len(key) != aesKeySize {
		return nil, errors.New("invalid encryption key")
	}
	return key, nil
}

func encryptWithKey(key, plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(encMagic)+len(nonce)+len(plaintext)+gcm.Overhead())
	out = append(out, encMagic...)
	out = append(out, nonce...)
	out = gcm.Seal(out, nonce, plaintext, nil)
	return out, nil
}

func decryptWithKey(key, data []byte) ([]byte, error) {
	payload, ok := bytes.CutPrefix(data, encMagic)
	if !ok {
		return nil, errInvalidData
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonceSize := gcm.NonceSize()
	if len(payload) < nonceSize+gcm.Overhead() {
		return nil, errInvalidData
	}
	return gcm.Open(nil, payload[:nonceSize], payload[nonceSize:], nil)
}
