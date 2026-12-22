package apikey

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"tianshu/server/internal/modules"
	"tianshu/server/internal/modules/apikey/internal/apikeydb"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/i18n"
)

type stubStore struct {
	createErr    error
	created      apikeydb.CreateAPIKeyParams
	byHash       apikeydb.GetAPIKeyByHashRow
	byHashErr    error
	touched      bool
	revokedUsers []uuid.UUID
}

func (s *stubStore) Create(_ context.Context, params *apikeydb.CreateAPIKeyParams) (apikeydb.CreateAPIKeyRow, error) {
	if s.createErr != nil {
		return apikeydb.CreateAPIKeyRow{}, s.createErr
	}
	s.created = *params
	return apikeydb.CreateAPIKeyRow{
		ID:        params.ID,
		UserID:    params.UserID,
		Name:      params.Name,
		KeyPrefix: params.KeyPrefix,
		KeySuffix: params.KeySuffix,
		Scopes:    params.Scopes,
		ExpiresAt: params.ExpiresAt,
	}, nil
}

func (s *stubStore) ListByUser(_ context.Context, _ uuid.UUID) ([]apikeydb.ListAPIKeysByUserRow, error) {
	return nil, nil
}

func (s *stubStore) GetByHash(_ context.Context, _ string) (apikeydb.GetAPIKeyByHashRow, error) {
	if s.byHashErr != nil {
		return apikeydb.GetAPIKeyByHashRow{}, s.byHashErr
	}
	return s.byHash, nil
}

func (s *stubStore) Revoke(_ context.Context, _, _ uuid.UUID) (int64, error) {
	return 0, nil
}

func (s *stubStore) RevokeByUser(_ context.Context, userID uuid.UUID) error {
	s.revokedUsers = append(s.revokedUsers, userID)
	return nil
}

func (s *stubStore) TouchLastUsed(_ context.Context, _ uuid.UUID) error {
	s.touched = true
	return nil
}

func TestGenerateAPIKeyUsesNeutralPrefixAndMaskedHints(t *testing.T) {
	rawKey, prefix, suffix, hash, err := generateAPIKey()
	if err != nil {
		t.Fatalf("generateAPIKey: %v", err)
	}
	if !strings.HasPrefix(rawKey, "sk_") {
		t.Fatalf("expected rawKey to start with sk_, got %q", rawKey)
	}
	if strings.HasPrefix(rawKey, "sk_admin_") {
		t.Fatalf("rawKey must not include user/role prefix sk_admin_, got %q", rawKey)
	}
	if len(rawKey) != len("sk_")+48 {
		t.Fatalf("expected rawKey length %d, got %d", len("sk_")+48, len(rawKey))
	}
	if prefix != rawKey[:len("sk_")+4] {
		t.Fatalf("expected display prefix %q, got %q", rawKey[:len("sk_")+4], prefix)
	}
	if suffix != rawKey[len(rawKey)-4:] || len(suffix) != 4 {
		t.Fatalf("expected display suffix %q, got %q", rawKey[len(rawKey)-4:], suffix)
	}
	if hash != hashKey(rawKey) || len(hash) != 64 {
		t.Fatalf("unexpected sha256 hash %q", hash)
	}
}

func TestServiceCreateValidationConflictAndI18n(t *testing.T) {
	ctx := context.Background()
	userID := uuid.New()

	// Blank name rejected with 422 VALIDATION_FAILED.
	svc := NewService(&stubStore{})
	if _, err := svc.Create(ctx, userID, []string{"item:read"}, CreateRequest{
		Name:   "   ",
		Scopes: []string{"item:read"},
	}); !apperr.HasCode(err, apperr.CodeValidationFailed) {
		t.Fatalf("expected %s for blank name, got %v", apperr.CodeValidationFailed, err)
	}

	// Scope escalation rejected with 403 API_KEY_INVALID_SCOPE.
	if _, err := svc.Create(ctx, userID, []string{"item:read"}, CreateRequest{
		Name:   "Cursor MCP",
		Scopes: []string{"user:read"},
	}); !apperr.HasCode(err, CodeInvalidScope) {
		t.Fatalf("expected %s for scope escalation, got %v", CodeInvalidScope, err)
	}

	// Conflict error mapped to 409 API_KEY_NAME_EXISTS.
	conflictSvc := NewService(&stubStore{
		createErr: apperr.Conflict(apperr.CodeConflict, "resource already exists"),
	})
	if _, err := conflictSvc.Create(ctx, userID, []string{"item:read"}, CreateRequest{
		Name:   "Cursor MCP",
		Scopes: []string{"item:read"},
	}); !apperr.HasCode(err, CodeNameExists) {
		t.Fatalf("expected %s on duplicate key name, got %v", CodeNameExists, err)
	}

	// Verify i18n bundles translate API_KEY_NAME_EXISTS in both locales.
	bundles, err := modules.LocaleBundles("apikey")
	if err != nil {
		t.Fatalf("LocaleBundles: %v", err)
	}
	cat, err := i18n.NewCatalog(bundles...)
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}
	if got := cat.Translate(i18n.LocaleZhCN, CodeNameExists, "fallback"); got == "fallback" {
		t.Fatalf("missing zh-CN translation for %s", CodeNameExists)
	}
	if got := cat.Translate(i18n.LocaleEnUS, CodeNameExists, "fallback"); got == "fallback" {
		t.Fatalf("missing en-US translation for %s", CodeNameExists)
	}
}

func TestValidateRawKeyRejectsDisabledOwnerWithoutTouchingLastUsed(t *testing.T) {
	ctx := context.Background()
	rawKey, _, _, _, err := generateAPIKey()
	if err != nil {
		t.Fatalf("generateAPIKey: %v", err)
	}

	disabledStore := &stubStore{
		byHash: apikeydb.GetAPIKeyByHashRow{
			ID:         uuid.New(),
			UserID:     uuid.New(),
			Scopes:     []string{"item:read"},
			UserStatus: "disabled",
		},
	}
	if _, valErr := NewService(disabledStore).ValidateRawKey(ctx, rawKey); !apperr.HasCode(valErr, CodeUnauthorized) {
		t.Fatalf("expected %s for disabled key owner, got %v", CodeUnauthorized, valErr)
	}
	if disabledStore.touched {
		t.Fatal("TouchLastUsed must not run for a disabled user's API key")
	}

	activeStore := &stubStore{
		byHash: apikeydb.GetAPIKeyByHashRow{
			ID:         uuid.New(),
			UserID:     uuid.New(),
			Scopes:     []string{"item:read"},
			UserStatus: "active",
		},
	}
	vk, err := NewService(activeStore).ValidateRawKey(ctx, rawKey)
	if err != nil {
		t.Fatalf("expected active owner key validation to succeed, got %v", err)
	}
	if !activeStore.touched || vk.UserID != activeStore.byHash.UserID {
		t.Fatalf("expected TouchLastUsed and matching UserID, touched=%v vk=%+v", activeStore.touched, vk)
	}
}
