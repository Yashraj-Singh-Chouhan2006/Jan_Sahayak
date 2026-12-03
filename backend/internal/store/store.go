package store

import (
	"context"
	"errors"

	"github.com/Yasraj-Singh-Chouhan/Jan_Sahayak/backend/internal/models"
)

var (
	// ErrNotFound is returned when a requested entity does not exist.
	ErrNotFound = errors.New("resource not found")
	// ErrForbidden is returned when the caller lacks ownership/role access to an entity.
	ErrForbidden = errors.New("forbidden")
)

// Store defines the persistence and vector-retrieval contract backed by either
// Supabase Postgres+pgvector or the seeded in-memory dummy store.
type Store interface {
	Mode() string
	Ping(ctx context.Context) error
	Close()

	// Schemes & RAG Chunks
	UpsertSchemeAndChunks(ctx context.Context, scheme *models.Scheme, chunks []models.SchemeChunk) error
	ListSchemes(ctx context.Context, stateCode, category, query string) ([]models.Scheme, error)
	GetSchemeBySlug(ctx context.Context, slug string) (*models.Scheme, error)
	SearchSchemeChunks(ctx context.Context, queryText string, queryVec []float32, stateCode, schemeSlug string, limit int) ([]models.SchemeChunk, error)

	// Citizens & Document Vault (all tenant reads and mutations require UserClaims)
	CreateCitizen(ctx context.Context, claims models.UserClaims, citizen *models.Citizen) error
	ListCitizens(ctx context.Context, claims models.UserClaims) ([]models.CitizenSummary, error)
	GetCitizen(ctx context.Context, claims models.UserClaims, citizenID string) (*models.CitizenSummary, error)
	GetCitizenByPhone(ctx context.Context, phone string) (*models.CitizenSummary, error)
	UpdateCitizen(ctx context.Context, claims models.UserClaims, citizen *models.Citizen) error
	DeleteCitizen(ctx context.Context, claims models.UserClaims, citizenID string) error

	CreateDocument(ctx context.Context, claims models.UserClaims, doc *models.CitizenDocument) error
	ListDocumentsByCitizen(ctx context.Context, claims models.UserClaims, citizenID string) ([]models.CitizenDocument, error)
	GetDocument(ctx context.Context, claims models.UserClaims, docID string) (*models.CitizenDocument, error)
	UpdateDocument(ctx context.Context, claims models.UserClaims, doc *models.CitizenDocument) error
	DeleteDocument(ctx context.Context, claims models.UserClaims, docID string) error

	// Conversations
	CreateConversation(ctx context.Context, claims models.UserClaims, conv *models.Conversation) error
	GetConversation(ctx context.Context, claims models.UserClaims, convID string) (*models.Conversation, error)
	UpdateConversation(ctx context.Context, claims models.UserClaims, conv *models.Conversation) error
	AppendTurn(ctx context.Context, claims models.UserClaims, turn *models.ConversationTurn) error
	ListTurns(ctx context.Context, claims models.UserClaims, convID string, limit int) ([]models.ConversationTurn, error)

	// Applications
	CreateApplication(ctx context.Context, claims models.UserClaims, app *models.Application) error
	ListApplications(ctx context.Context, claims models.UserClaims, citizenID, status string) ([]models.Application, error)
	GetApplication(ctx context.Context, claims models.UserClaims, appID string) (*models.Application, error)
	UpdateApplication(ctx context.Context, claims models.UserClaims, app *models.Application) error
}
