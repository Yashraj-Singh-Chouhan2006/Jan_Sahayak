package storage

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// ObjectStorage abstracts private document binary storage (Supabase Storage or local demo memory).
type ObjectStorage interface {
	Upload(ctx context.Context, objectPath, mimeType string, data []byte) error
	Delete(ctx context.Context, objectPath string) error
	Mode() string
}

// SupabaseStorage uploads raw citizen documents to a private Supabase Storage bucket via REST.
type SupabaseStorage struct {
	baseURL    string
	serviceKey string
	bucket     string
	httpClient *http.Client
}

// NewSupabaseStorage creates a Supabase Storage REST client using the service role key.
func NewSupabaseStorage(supabaseURL, serviceKey, bucket string) *SupabaseStorage {
	return &SupabaseStorage{
		baseURL:    strings.TrimRight(supabaseURL, "/"),
		serviceKey: serviceKey,
		bucket:     bucket,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

func (s *SupabaseStorage) Mode() string {
	return "supabase-storage"
}

func (s *SupabaseStorage) Upload(ctx context.Context, objectPath, mimeType string, data []byte) error {
	url := fmt.Sprintf("%s/storage/v1/object/%s/%s", s.baseURL, s.bucket, strings.TrimLeft(objectPath, "/"))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.serviceKey)
	req.Header.Set("apikey", s.serviceKey)
	req.Header.Set("Content-Type", mimeType)
	req.Header.Set("x-upsert", "true")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("supabase storage upload: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("supabase storage upload status %d: %s", resp.StatusCode, string(body))
	}
	return nil
}

func (s *SupabaseStorage) Delete(ctx context.Context, objectPath string) error {
	url := fmt.Sprintf("%s/storage/v1/object/%s/%s", s.baseURL, s.bucket, strings.TrimLeft(objectPath, "/"))
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.serviceKey)
	req.Header.Set("apikey", s.serviceKey)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("supabase storage delete: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("supabase storage delete status %d", resp.StatusCode)
	}
	return nil
}

// MemoryObjectStorage stores uploaded document bytes in memory for dummy/demo runs.
type MemoryObjectStorage struct {
	mu      sync.RWMutex
	objects map[string][]byte
}

// NewMemoryObjectStorage constructs an in-memory object store.
func NewMemoryObjectStorage() *MemoryObjectStorage {
	return &MemoryObjectStorage{
		objects: make(map[string][]byte),
	}
}

func (m *MemoryObjectStorage) Mode() string {
	return "memory-storage"
}

func (m *MemoryObjectStorage) Upload(_ context.Context, objectPath, _ string, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := make([]byte, len(data))
	copy(cp, data)
	m.objects[objectPath] = cp
	return nil
}

func (m *MemoryObjectStorage) Delete(_ context.Context, objectPath string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.objects, objectPath)
	return nil
}

// GetRawBytes returns raw stored bytes (for verification/tests that storage holds ciphertext).
func (m *MemoryObjectStorage) GetRawBytes(objectPath string) ([]byte, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	b, ok := m.objects[objectPath]
	if !ok {
		return nil, false
	}
	cp := make([]byte, len(b))
	copy(cp, b)
	return cp, true
}

const encEnvelopePrefix = "JSE1"

// EncryptedObjectStorage wraps any ObjectStorage with AES-256-GCM authenticated encryption at rest
// so raw Aadhaar/identity uploads are never stored as plaintext bytes in Supabase/memory buckets.
type EncryptedObjectStorage struct {
	inner ObjectStorage
	aead  cipher.AEAD
}

// NewEncryptedObjectStorage constructs an AES-256-GCM encrypting storage wrapper.
// If keyMaterial is empty (local/dev only), an ephemeral per-process 256-bit key is generated.
func NewEncryptedObjectStorage(inner ObjectStorage, keyMaterial string) (*EncryptedObjectStorage, error) {
	var key [32]byte
	if strings.TrimSpace(keyMaterial) == "" {
		if _, err := rand.Read(key[:]); err != nil {
			return nil, fmt.Errorf("generate ephemeral storage key: %w", err)
		}
	} else {
		key = sha256.Sum256([]byte(strings.TrimSpace(keyMaterial)))
	}
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, fmt.Errorf("init aes cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("init gcm: %w", err)
	}
	return &EncryptedObjectStorage{inner: inner, aead: aead}, nil
}

func (e *EncryptedObjectStorage) Mode() string {
	return e.inner.Mode() + "+aes256gcm"
}

func (e *EncryptedObjectStorage) Upload(ctx context.Context, objectPath, mimeType string, data []byte) error {
	nonce := make([]byte, e.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return fmt.Errorf("generate nonce: %w", err)
	}
	sealed := e.aead.Seal(nil, nonce, data, []byte(objectPath))
	payload := make([]byte, 0, len(encEnvelopePrefix)+len(nonce)+len(sealed))
	payload = append(payload, []byte(encEnvelopePrefix)...)
	payload = append(payload, nonce...)
	payload = append(payload, sealed...)
	return e.inner.Upload(ctx, objectPath, "application/octet-stream", payload)
}

func (e *EncryptedObjectStorage) Delete(ctx context.Context, objectPath string) error {
	return e.inner.Delete(ctx, objectPath)
}

// DecryptEnvelope decrypts bytes encrypted by EncryptedObjectStorage (used for integrity verification).
func (e *EncryptedObjectStorage) DecryptEnvelope(objectPath string, payload []byte) ([]byte, error) {
	pLen := len(encEnvelopePrefix)
	nSize := e.aead.NonceSize()
	if len(payload) < pLen+nSize || string(payload[:pLen]) != encEnvelopePrefix {
		return nil, errors.New("invalid encrypted storage envelope")
	}
	nonce := payload[pLen : pLen+nSize]
	ciphertext := payload[pLen+nSize:]
	return e.aead.Open(nil, nonce, ciphertext, []byte(objectPath))
}
