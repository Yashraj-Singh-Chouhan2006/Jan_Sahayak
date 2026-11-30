package rag_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/gemini"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/rag"
	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/store"
)

func TestIngestAndRetrieveAllFiveSchemesAndMySchemeCorpus(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	ai := gemini.NewDemoFallbackClient(1536)

	schemesDir := filepath.Join("..", "..", "data", "schemes")
	mySchemePath := rag.ResolveMySchemeDatasetPath()
	nSchemes, nChunks, err := rag.IngestFullKnowledgeBase(ctx, schemesDir, mySchemePath, ai, mem, 0)
	if err != nil {
		t.Fatalf("IngestFullKnowledgeBase failed: %v", err)
	}
	if mySchemePath != "" && nSchemes < 2000 {
		t.Fatalf("expected >= 2000 MyScheme + flagship schemes ingested, got %d", nSchemes)
	}
	if nChunks < 15 {
		t.Fatalf("expected >= 15 chunks, got %d", nChunks)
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

	if mySchemePath != "" {
		t.Run("real myscheme scholarship query", func(t *testing.T) {
			chunks, err := retriever.RetrieveContext(ctx, &models.Citizen{StateCode: "MP"}, "post matric scholarship scheduled caste student", "", 5)
			if err != nil {
				t.Fatalf("RetrieveContext error: %v", err)
			}
			if len(chunks) == 0 {
				t.Fatalf("expected real scholarship chunks from MyScheme dataset, got 0")
			}
			joined := strings.ToLower(chunks[0].SchemeNameEn + " " + chunks[0].Content)
			if !strings.Contains(joined, "scholarship") {
				t.Fatalf("expected top match to relate to scholarship, got %q (%q)", chunks[0].SchemeNameEn, chunks[0].SchemeSlug)
			}
		})
	}
}
