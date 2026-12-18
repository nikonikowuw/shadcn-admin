//go:build integration

package app_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"tianshu/server/internal/modules/auth"
	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/security"
)

func TestIntegrationAuthRefreshGraceWindowAndReuseRevocation(t *testing.T) {
	application, pool := setupIntegrationApp(t)
	h := application.Handler()
	originHeaders := map[string]string{"Origin": "http://localhost:5173"}

	// 1. Register -> cookie1.
	regRec := doJSON(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":        "grace@example.com",
		"password":     "Str0ngPass!123",
		"display_name": "Grace",
	}, nil)
	if regRec.Code != http.StatusCreated {
		t.Fatalf("expected register 201, got %d: %s", regRec.Code, regRec.Body.String())
	}
	cookie1 := findCookie(t, regRec, auth.RefreshCookieName)
	if cookie1 == nil || cookie1.Value == "" {
		t.Fatalf("expected refresh cookie1 after register, got %+v", cookie1)
	}

	// 2. Rotate cookie1 -> cookie2.
	rotateRec := doJSON(t, h, http.MethodPost, "/api/v1/auth/refresh", nil, originHeaders, cookie1)
	if rotateRec.Code != http.StatusOK {
		t.Fatalf("expected first refresh 200, got %d: %s", rotateRec.Code, rotateRec.Body.String())
	}
	cookie2 := findCookie(t, rotateRec, auth.RefreshCookieName)
	if cookie2 == nil || cookie2.Value == "" || cookie2.Value == cookie1.Value {
		t.Fatalf("expected rotated cookie2, got %+v", cookie2)
	}

	// 3. Immediately replay cookie1 (concurrent tab race): 401 AUTH_REFRESH_STALE
	// and the response must not clear the refresh cookie written by the other tab.
	staleRec := doJSON(t, h, http.MethodPost, "/api/v1/auth/refresh", nil, originHeaders, cookie1)
	if staleRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 AUTH_REFRESH_STALE, got %d: %s", staleRec.Code, staleRec.Body.String())
	}
	var staleErr apperr.AppError
	if err := json.Unmarshal(staleRec.Body.Bytes(), &staleErr); err != nil {
		t.Fatalf("decode stale error body: %v", err)
	}
	if staleErr.Code != auth.CodeRefreshStale {
		t.Fatalf("expected code %s, got %+v", auth.CodeRefreshStale, staleErr)
	}
	if cleared := findCookie(t, staleRec, auth.RefreshCookieName); cleared != nil &&
		(cleared.MaxAge < 0 || (!cleared.Expires.IsZero() && cleared.Expires.Before(time.Now()))) {
		t.Fatalf("AUTH_REFRESH_STALE must not clear the refresh cookie, got Set-Cookie %+v", cleared)
	}

	// 4. cookie2 still rotates successfully: the family was not revoked by the stale replay.
	rotate2Rec := doJSON(t, h, http.MethodPost, "/api/v1/auth/refresh", nil, originHeaders, cookie2)
	if rotate2Rec.Code != http.StatusOK {
		t.Fatalf("expected cookie2 refresh 200 after stale replay, got %d: %s", rotate2Rec.Code, rotate2Rec.Body.String())
	}
	cookie3 := findCookie(t, rotate2Rec, auth.RefreshCookieName)
	if cookie3 == nil || cookie3.Value == "" || cookie3.Value == cookie2.Value {
		t.Fatalf("expected rotated cookie3, got %+v", cookie3)
	}

	// 5. Rewind cookie1's revoked_at beyond the grace window, then replay it:
	// 401 AUTH_REFRESH_REUSED and the entire family is revoked.
	ctx := context.Background()
	oldHash := security.HashToken(cookie1.Value)
	rewound, err := pool.Exec(ctx,
		"UPDATE refresh_tokens SET revoked_at = NOW() - INTERVAL '1 minute' WHERE token_hash = $1",
		oldHash,
	)
	if err != nil {
		t.Fatalf("rewind revoked_at failed: %v", err)
	}
	if rewound.RowsAffected() != 1 {
		t.Fatalf("expected 1 rewound refresh token row, got %d", rewound.RowsAffected())
	}

	reuseRec := doJSON(t, h, http.MethodPost, "/api/v1/auth/refresh", nil, originHeaders, cookie1)
	if reuseRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 AUTH_REFRESH_REUSED, got %d: %s", reuseRec.Code, reuseRec.Body.String())
	}
	var reuseErr apperr.AppError
	if err := json.Unmarshal(reuseRec.Body.Bytes(), &reuseErr); err != nil {
		t.Fatalf("decode reuse error body: %v", err)
	}
	if reuseErr.Code != auth.CodeRefreshReused {
		t.Fatalf("expected code %s, got %+v", auth.CodeRefreshReused, reuseErr)
	}

	// cookie2 and the newest cookie3 are now both rejected, and the latest token
	// specifically reports reuse because the family revocation revoked it.
	for name, c := range map[string]*http.Cookie{"cookie2": cookie2, "cookie3": cookie3} {
		rec := doJSON(t, h, http.MethodPost, "/api/v1/auth/refresh", nil, originHeaders, c)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected %s rejected after family revocation, got %d: %s", name, rec.Code, rec.Body.String())
		}
		if name == "cookie3" {
			var body apperr.AppError
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode cookie3 error body: %v", err)
			}
			if body.Code != auth.CodeRefreshReused {
				t.Fatalf("expected cookie3 to report %s after family revocation, got %+v", auth.CodeRefreshReused, body)
			}
		}
	}

	var activeInFamily int
	if err := pool.QueryRow(ctx,
		`SELECT count(*)
		 FROM refresh_tokens
		 WHERE family_id = (SELECT family_id FROM refresh_tokens WHERE token_hash = $1)
		   AND revoked_at IS NULL`,
		oldHash,
	).Scan(&activeInFamily); err != nil {
		t.Fatalf("count active tokens in family failed: %v", err)
	}
	if activeInFamily != 0 {
		t.Fatalf("expected entire refresh token family revoked, %d active rows remain", activeInFamily)
	}
}
