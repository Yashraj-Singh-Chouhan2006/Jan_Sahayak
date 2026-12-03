package storage_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/storage"
)

func TestEncryptedObjectStorageProtectsRawPIIAtRest(t *testing.T) {
	ctx := context.Background()
	rawStore := storage.NewMemoryObjectStorage()
	encStore, err := storage.NewEncryptedObjectStorage(rawStore, "strong-test-vault-encryption-secret-32chars")
	if err != nil {
		t.Fatalf("NewEncryptedObjectStorage: %v", err)
	}

	objectPath := "user-1/citizen-1/doc-1.png"
	plaintext := []byte("CONFIDENTIAL_AADHAAR_SCAN_1234_5678_9012_PLAINTEXT")
	if err := encStore.Upload(ctx, objectPath, "image/png", plaintext); err != nil {
		t.Fatalf("Upload failed: %v", err)
	}

	rawStored, ok := rawStore.GetRawBytes(objectPath)
	if !ok {
		t.Fatalf("expected encrypted object at %s", objectPath)
	}
	if !strings.HasPrefix(string(rawStored), "JSE1") {
		t.Fatalf("expected JSE1 encrypted envelope header, got %q", string(rawStored[:min(8, len(rawStored))]))
	}
	if bytes.Contains(rawStored, []byte("CONFIDENTIAL_AADHAAR")) || bytes.Contains(rawStored, []byte("1234_5678")) {
		t.Fatalf("plaintext PII leaked into underlying storage bytes")
	}

	dec, err := encStore.DecryptEnvelope(objectPath, rawStored)
	if err != nil {
		t.Fatalf("DecryptEnvelope failed: %v", err)
	}
	if !bytes.Equal(dec, plaintext) {
		t.Fatalf("decrypted mismatch: got %q, want %q", dec, plaintext)
	}

	// Cross-path AAD tampering must fail decryption cleanly.
	if _, err := encStore.DecryptEnvelope("user-2/citizen-2/doc-1.png", rawStored); err == nil {
		t.Fatalf("expected AAD mismatch failure when decrypting with wrong object path")
	}
}
