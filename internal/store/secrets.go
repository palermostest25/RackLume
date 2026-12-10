// SPDX-License-Identifier: MIT

package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
)

// Secrets is a small encrypted key/value store for integration credentials.
// Values are AES-256-GCM encrypted with a key kept in secret.key beside it.
// Secrets are never returned to browsers: the UI only learns whether a field
// is set. Board exports never include them.
type Secrets struct {
	mu   sync.Mutex
	path string
	aead cipher.AEAD
	data map[string]map[string]string // owner -> field -> ciphertext(b64)
}

func openSecrets(dir string) (*Secrets, error) {
	keyPath := filepath.Join(dir, "secret.key")
	key, err := os.ReadFile(keyPath)
	if errors.Is(err, os.ErrNotExist) {
		key = make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
		if err := atomicWrite(keyPath, key, 0o600); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("%s must be 32 bytes", keyPath)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	s := &Secrets{path: filepath.Join(dir, "secrets.json"), aead: aead, data: map[string]map[string]string{}}
	b, err := os.ReadFile(s.path)
	if err == nil {
		if err := json.Unmarshal(b, &s.data); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return s, nil
}

// Get decrypts one secret; "" if unset.
func (s *Secrets) Get(owner, field string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	ct, ok := s.data[owner][field]
	if !ok {
		return ""
	}
	raw, err := base64.StdEncoding.DecodeString(ct)
	if err != nil || len(raw) < s.aead.NonceSize() {
		return ""
	}
	n := s.aead.NonceSize()
	pt, err := s.aead.Open(nil, raw[:n], raw[n:], []byte(owner+"/"+field))
	if err != nil {
		return ""
	}
	return string(pt)
}

// Has reports whether a secret is set.
func (s *Secrets) Has(owner, field string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.data[owner][field]
	return ok
}

// Set stores (or with "" deletes) a secret.
func (s *Secrets) Set(owner, field, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if value == "" {
		delete(s.data[owner], field)
		if len(s.data[owner]) == 0 {
			delete(s.data, owner)
		}
		return s.flush()
	}
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return err
	}
	ct := s.aead.Seal(nonce, nonce, []byte(value), []byte(owner+"/"+field))
	if s.data[owner] == nil {
		s.data[owner] = map[string]string{}
	}
	s.data[owner][field] = base64.StdEncoding.EncodeToString(ct)
	return s.flush()
}

// DeleteOwner removes all secrets of an owner.
func (s *Secrets) DeleteOwner(owner string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.data, owner)
	return s.flush()
}

func (s *Secrets) flush() error {
	b, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(s.path, b, 0o600)
}
