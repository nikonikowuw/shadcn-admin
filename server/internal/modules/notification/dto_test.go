package notification

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"tianshu/server/internal/platform/apperr"
	"tianshu/server/internal/platform/httpx"
)

func TestIsSafeActionURL(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"", true},
		{"/", true},
		{"/system/tasks", true},
		{"/settings/sessions?tab=active", true},
		{"//evil.example/phish", false},
		{"https://evil.example", false},
		{"javascript:alert(1)", false},
		{"/ok\r\nSet-Cookie: a=b", false},
		{`/ok\evil`, false},
		{"relative/path", false},
	}

	for _, tc := range cases {
		if got := isSafeActionURL(tc.url); got != tc.want {
			t.Errorf("isSafeActionURL(%q) = %v, want %v", tc.url, got, tc.want)
		}
	}
}

func TestListQueryBindQuery(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/notifications?page=2&limit=10&category=task&read=unread", nil)
	q, err := httpx.BindQuery[ListQuery](req)
	if err != nil {
		t.Fatalf("BindQuery[ListQuery] failed: %v", err)
	}
	if q.Page != 2 || q.Limit != 10 || q.Category != CategoryTask || q.Read != "unread" {
		t.Fatalf("unexpected bound ListQuery: %+v", q)
	}

	invalidReq := httptest.NewRequest(http.MethodGet, "/api/v1/notifications?page=10001&limit=101&category=unknown", nil)
	_, err = httpx.BindQuery[ListQuery](invalidReq)
	appErr, ok := apperr.As(err)
	if !ok || appErr.HTTPStatus != http.StatusUnprocessableEntity || appErr.Code != apperr.CodeValidationFailed {
		t.Fatalf("expected 422 VALIDATION_FAILED for invalid ListQuery, got: %v", err)
	}
}

func TestNormalizeListPaginationBounds(t *testing.T) {
	page, limit := normalizeListPagination(10001, 101)
	if page != maxListPage || limit != maxListPageSize {
		t.Fatalf("pagination = (%d, %d), want (%d, %d)", page, limit, maxListPage, maxListPageSize)
	}

	page, limit = normalizeListPagination(0, 0)
	if page != 1 || limit != defaultListPageSize {
		t.Fatalf("default pagination = (%d, %d), want (1, %d)", page, limit, defaultListPageSize)
	}
}

func TestAnnouncementListQueryBindQuery(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/announcements?page=3&limit=25&status=published&severity=warning&search=maintenance", nil)
	q, err := httpx.BindQuery[AnnouncementListQuery](req)
	if err != nil {
		t.Fatalf("BindQuery[AnnouncementListQuery] failed: %v", err)
	}
	if q.Page != 3 || q.Limit != 25 || q.Status != AnnouncementPublished || q.Severity != SeverityWarning || q.Search != "maintenance" {
		t.Fatalf("unexpected bound AnnouncementListQuery: %+v", q)
	}

	invalidReq := httptest.NewRequest(http.MethodGet, "/api/v1/announcements?page=10001&status=invalid&severity=fatal", nil)
	_, err = httpx.BindQuery[AnnouncementListQuery](invalidReq)
	appErr, ok := apperr.As(err)
	if !ok || appErr.HTTPStatus != http.StatusUnprocessableEntity || appErr.Code != apperr.CodeValidationFailed {
		t.Fatalf("expected 422 VALIDATION_FAILED for invalid AnnouncementListQuery, got: %v", err)
	}
}
