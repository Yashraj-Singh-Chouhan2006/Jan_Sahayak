package rag_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/gemini"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/rag"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/store"
)

func TestIngestAndRetrieveAllFiveSchemes(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	ai := gemini.NewDemoFallbackClient(1536)

	schemesDir := filepath.Join("..", "..", "data", "schemes")
	nSchemes, nChunks, err := rag.IngestSchemesDir(ctx, schemesDir, ai, mem)
	if err != nil {
		t.Fatalf("IngestSchemesDir failed: %v", err)
	}
	if nSchemes != 5 {
		t.Fatalf("expected 5 schemes ingested, got %d", nSchemes)
	}
	if nChunks < 15 {
		t.Fatalf("expected >= 15 chunks across 5 schemes, got %d", nChunks)
	}

	retriever := rag.NewRetriever(ai, mem)

	queries := []struct {
		name         string
		query        string
		state        string
		expectedSlug string
	}{
		{"hindi farmer", "किसान सम्मान निधि के लिए अप्लाई करना है", "MP", "pm-kisan"},
		{"ladli behna", "लाड़ली बहना योजना की पात्रता क्या है", "MP", "ladli-behna"},
		{"ayushman hospital", "hospital treatment medical health cover ayushman", "ALL", "ayushman-bharat"},
		{"mudra tailoring loan", "tailoring business ke liye mudra loan chahiye", "ALL", "pm-mudra"},
		{"awas rural house", "कच्चे घर के लिए आवास योजना", "ALL", "pm-awas-gramin"},
	}

	for _, tc := range queries {
		t.Run(tc.name, func(t *testing.T) {
			citizen := &models.Citizen{StateCode: tc.state}
			chunks, err := retriever.RetrieveContext(ctx, citizen, tc.query, "", 3)
			if err != nil {
				t.Fatalf("RetrieveContext error: %v", err)
			}
			if len(chunks) == 0 {
				t.Fatalf("expected retrieved chunks, got 0")
			}
			if chunks[0].SchemeSlug != tc.expectedSlug {
				t.Fatalf("top chunk slug = %q, want %q (top section=%q, sim=%.3f)",
					chunks[0].SchemeSlug, tc.expectedSlug, chunks[0].SectionTitle, chunks[0].Similarity)
			}
		})
	}
}
