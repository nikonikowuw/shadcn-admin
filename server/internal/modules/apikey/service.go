package apikey

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/apikey/internal/apikeydb"
	"tianshu/server/internal/platform/apperr"
)

// KeyPrefix is the fixed prefix for all generated personal API keys.
const KeyPrefix = "sk_admin_"

// Service implements personal API key lifecycle and verification.
type Service struct {
	repo *Repository
}

// NewService constructs a Service.
func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// Create issues a new API key for userID, ensuring requested scopes do not exceed callerPermissions.
func (s *Service) Create(ctx context.Context, userID uuid.UUID, callerPermissions []string, req CreateRequest) (CreateResponse, error) {
	if !scopesAllowed(req.Scopes, callerPermissions) {
		return CreateResponse{}, errInvalidScope()
	}

	rawKey, prefix, hash, err := generateAPIKey()
	if err != nil {
		return CreateResponse{}, apperr.Internal(err)
	}

	id, err := uuid.NewV7()
	if err != nil {
		return CreateResponse{}, apperr.Internal(err)
	}

	var expiresAt *time.Time
	if req.ExpiresInDays != nil {
		t := time.Now().UTC().Add(time.Duration(*req.ExpiresInDays) * 24 * time.Hour)
		expiresAt = &t
	}

	row, err := s.repo.Create(ctx, &apikeydb.CreateAPIKeyParams{
		ID:        id,
		UserID:    userID,
		Name:      strings.TrimSpace(req.Name),
		KeyPrefix: prefix,
		KeyHash:   hash,
		Scopes:    dedupeStrings(req.Scopes),
		ExpiresAt: expiresAt,
	})
	if err != nil {
		return CreateResponse{}, err
	}

	return CreateResponse{
		Response: Response{
			ID:         row.ID,
			UserID:     row.UserID,
			Name:       row.Name,
			KeyPrefix:  row.KeyPrefix,
			Scopes:     row.Scopes,
			ExpiresAt:  row.ExpiresAt,
			LastUsedAt: row.LastUsedAt,
			CreatedAt:  row.CreatedAt,
			UpdatedAt:  row.UpdatedAt,
		},
		RawKey: rawKey,
	}, nil
}

// ListByUser returns all active (non-revoked) API keys owned by userID.
func (s *Service) ListByUser(ctx context.Context, userID uuid.UUID) ([]Response, error) {
	rows, err := s.repo.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	res := make([]Response, 0, len(rows))
	for i := range rows {
		row := &rows[i]
		res = append(res, Response{
			ID:         row.ID,
			UserID:     row.UserID,
			Name:       row.Name,
			KeyPrefix:  row.KeyPrefix,
			Scopes:     row.Scopes,
			ExpiresAt:  row.ExpiresAt,
			LastUsedAt: row.LastUsedAt,
			CreatedAt:  row.CreatedAt,
			UpdatedAt:  row.UpdatedAt,
		})
	}
	return res, nil
}

// Revoke soft-revokes an API key owned by userID.
func (s *Service) Revoke(ctx context.Context, id, userID uuid.UUID) error {
	n, err := s.repo.Revoke(ctx, id, userID)
	if err != nil {
		return err
	}
	if n == 0 {
		return errNotFound()
	}
	return nil
}

// ValidateRawKey verifies a raw API key, checks expiration, and returns its identity and scopes.
func (s *Service) ValidateRawKey(ctx context.Context, rawKey string) (ValidatedKey, error) {
	if !strings.HasPrefix(rawKey, KeyPrefix) {
		return ValidatedKey{}, apperr.Unauthorized(CodeInvalidKey, "invalid api key")
	}
	hash := hashKey(rawKey)
	row, err := s.repo.GetByHash(ctx, hash)
	if err != nil {
		var appErr *apperr.AppError
		if errors.As(err, &appErr) && appErr.Code == apperr.CodeNotFound {
			return ValidatedKey{}, apperr.Unauthorized(CodeInvalidKey, "invalid api key")
		}
		return ValidatedKey{}, err
	}
	if isExpired(row.ExpiresAt, time.Now().UTC()) {
		return ValidatedKey{}, apperr.Unauthorized(CodeExpiredKey, "api key expired")
	}

	// Best-effort last_used_at update.
	if err := s.repo.TouchLastUsed(ctx, row.ID); err != nil {
		return ValidatedKey{}, err
	}

	return ValidatedKey{
		KeyID:  row.ID,
		UserID: row.UserID,
		Scopes: row.Scopes,
	}, nil
}

func generateAPIKey() (rawKey, prefix, hash string, err error) {
	buf := make([]byte, 24)
	if _, err = rand.Read(buf); err != nil {
		return "", "", "", err
	}
	rawKey = KeyPrefix + hex.EncodeToString(buf)
	prefix = rawKey[:17] // "sk_admin_" + 8 hex chars
	hash = hashKey(rawKey)
	return rawKey, prefix, hash, nil
}

func hashKey(rawKey string) string {
	sum := sha256.Sum256([]byte(rawKey))
	return hex.EncodeToString(sum[:])
}

func scopesAllowed(requested, callerPerms []string) bool {
	allowed := make(map[string]struct{}, len(callerPerms))
	for _, p := range callerPerms {
		if p == "*" {
			return true
		}
		allowed[p] = struct{}{}
	}
	for _, s := range requested {
		if _, ok := allowed[s]; !ok {
			return false
		}
	}
	return true
}

func dedupeStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}
