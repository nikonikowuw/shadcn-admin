package auditlog

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/auditlog/internal/auditlogdb"
	"tianshu/server/internal/platform/logger"
	"tianshu/server/internal/platform/middleware"
	"tianshu/server/internal/platform/security"
)

const (
	maxCapturedRequestBytes  = 8 * 1024
	maxStoredRequestBytes    = 4 * 1024
	maxCapturedResponseBytes = 4 * 1024
)

var sensitiveKeys = map[string]struct{}{
	"password":      {},
	"old_password":  {},
	"new_password":  {},
	"token":         {},
	"access_token":  {},
	"refresh_token": {},
	"secret":        {},
}

// Middleware automatically captures both authentication events (login_logs) and
// administrative write operations (operation_logs) and dispatches them asynchronously.
func Middleware(recorder *Recorder, ipResolver *middleware.IPResolver) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if recorder == nil {
				next.ServeHTTP(w, r)
				return
			}

			authEvent, isAuthEvent := matchAuthEvent(r.Method, r.URL.Path)
			isWriteOp := !isAuthEvent && isWriteMethod(r.Method)
			if !isAuthEvent && !isWriteOp {
				next.ServeHTTP(w, r)
				return
			}

			start := time.Now()
			ctx, principalSlot := security.WithPrincipalSlot(r.Context())
			r = r.WithContext(ctx)

			rawBody := readAndRestoreBody(r)
			rec := &responseCapture{
				ResponseWriter: w,
				statusCode:     http.StatusOK,
			}

			next.ServeHTTP(rec, r)

			clientIP := ""
			if ipResolver != nil {
				clientIP = ipResolver.ClientIP(r)
			}
			reqID := logger.RequestIDFromContext(ctx)
			userAgent := truncateString(r.UserAgent(), 512)

			var userID *uuid.UUID
			var userRole string
			if p, ok := principalSlot.Get(); ok {
				uid := p.UserID
				userID = &uid
				userRole = p.Role
			}

			if isAuthEvent {
				// Only record refresh failures to avoid flooding login_logs on normal token rotations.
				if authEvent == "refresh_failed" && rec.statusCode < http.StatusBadRequest {
					return
				}
				status := "success"
				failReason := ""
				if rec.statusCode >= http.StatusBadRequest {
					status = "failed"
					failReason = extractErrorMessage(rec.body.Bytes())
				}
				email := extractEmail(rawBody)
				if userID == nil && status == "success" {
					userID = extractUserIDFromResponse(rec.body.Bytes())
				}
				recorder.RecordLogin(&auditlogdb.InsertLoginLogParams{
					RequestID:  reqID,
					UserID:     userID,
					Email:      email,
					Event:      authEvent,
					Status:     status,
					ClientIp:   clientIP,
					UserAgent:  userAgent,
					FailReason: truncateString(failReason, 512),
					CreatedAt:  time.Now().UTC(),
				})
				return
			}

			errMsg := ""
			if rec.statusCode >= http.StatusBadRequest {
				errMsg = extractErrorMessage(rec.body.Bytes())
			}

			recorder.RecordOperation(&auditlogdb.InsertOperationLogParams{
				RequestID:    reqID,
				UserID:       userID,
				UserRole:     userRole,
				Module:       deriveModule(r.URL.Path),
				Action:       deriveAction(r.Method),
				Method:       r.Method,
				Path:         r.URL.Path,
				Query:        truncateString(r.URL.RawQuery, 512),
				StatusCode:   safeStatusCode(rec.statusCode),
				LatencyMs:    time.Since(start).Milliseconds(),
				ClientIp:     clientIP,
				UserAgent:    userAgent,
				RequestBody:  sanitizeRequestBody(rawBody),
				ErrorMessage: truncateString(errMsg, 512),
				CreatedAt:    time.Now().UTC(),
			})
		})
	}
}

type responseCapture struct {
	http.ResponseWriter
	statusCode int
	body       bytes.Buffer
}

func (w *responseCapture) WriteHeader(code int) {
	w.statusCode = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *responseCapture) Write(b []byte) (int, error) {
	if w.body.Len() < maxCapturedResponseBytes {
		remain := maxCapturedResponseBytes - w.body.Len()
		if len(b) <= remain {
			_, _ = w.body.Write(b)
		} else {
			_, _ = w.body.Write(b[:remain])
		}
	}
	return w.ResponseWriter.Write(b)
}

func (w *responseCapture) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func isWriteMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func matchAuthEvent(method, path string) (string, bool) {
	if method != http.MethodPost {
		return "", false
	}
	switch strings.TrimSuffix(path, "/") {
	case "/api/v1/auth/login":
		return "login", true
	case "/api/v1/auth/logout":
		return "logout", true
	case "/api/v1/auth/register":
		return "register", true
	case "/api/v1/auth/setup":
		return "setup", true
	case "/api/v1/auth/refresh":
		return "refresh_failed", true
	default:
		return "", false
	}
}

func deriveModule(path string) string {
	trimmed := strings.TrimPrefix(path, "/api/v1/")
	trimmed = strings.TrimPrefix(trimmed, "/")
	seg, _, _ := strings.Cut(trimmed, "/")
	return seg
}

func deriveAction(method string) string {
	switch method {
	case http.MethodPost:
		return "create"
	case http.MethodPut, http.MethodPatch:
		return "update"
	case http.MethodDelete:
		return "delete"
	default:
		return strings.ToLower(method)
	}
}

func readAndRestoreBody(r *http.Request) []byte {
	if r.Body == nil {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, maxCapturedRequestBytes+1))
	if err != nil {
		return nil
	}
	// Restore the full unread remainder so downstream handlers see the exact original stream.
	r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(data), r.Body))
	if len(data) > maxCapturedRequestBytes {
		return data[:maxCapturedRequestBytes]
	}
	return data
}

func sanitizeRequestBody(raw []byte) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return ""
	}
	var payload any
	if err := json.Unmarshal(trimmed, &payload); err == nil {
		scrubSensitive(payload)
		if encoded, err := json.Marshal(payload); err == nil {
			return truncateString(string(encoded), maxStoredRequestBytes)
		}
	}
	return truncateString(string(trimmed), maxStoredRequestBytes)
}

func scrubSensitive(v any) {
	switch node := v.(type) {
	case map[string]any:
		for k, val := range node {
			if _, ok := sensitiveKeys[strings.ToLower(k)]; ok {
				node[k] = "[REDACTED]"
				continue
			}
			scrubSensitive(val)
		}
	case []any:
		for _, item := range node {
			scrubSensitive(item)
		}
	}
}

func extractEmail(raw []byte) string {
	var body struct {
		Email string `json:"email"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return ""
	}
	return strings.TrimSpace(body.Email)
}

func extractErrorMessage(raw []byte) string {
	var body struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return ""
	}
	if body.Message != "" {
		return body.Message
	}
	return body.Code
}

func extractUserIDFromResponse(raw []byte) *uuid.UUID {
	var body struct {
		User *struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if err := json.Unmarshal(raw, &body); err != nil || body.User == nil {
		return nil
	}
	id, err := uuid.Parse(body.User.ID)
	if err != nil {
		return nil
	}
	return &id
}

func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}

func safeStatusCode(code int) int32 {
	if code < 0 {
		return 0
	}
	if code > 999 {
		return 999
	}
	return int32(code) //nolint:gosec // bounded to [0, 999]
}
