package auditlog

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/auditlog/internal/auditlogdb"
	"tianshu/server/internal/platform/logger"
	"tianshu/server/internal/platform/middleware"
	"tianshu/server/internal/platform/security"
)

const (
	maxCapturedRequestBytes    = 8 * 1024
	maxStoredRequestBytes      = 4 * 1024
	maxCapturedResponseBytes   = 4 * 1024
	redactedUnparsableBodyText = "[UNPARSABLE_OR_TRUNCATED_BODY_REDACTED]"
)

var sensitiveKeys = map[string]struct{}{
	"password":         {},
	"old_password":     {},
	"oldpassword":      {},
	"new_password":     {},
	"newpassword":      {},
	"confirm_password": {},
	"confirmpassword":  {},
	"current_password": {},
	"currentpassword":  {},
	"token":            {},
	"access_token":     {},
	"accesstoken":      {},
	"refresh_token":    {},
	"refreshtoken":     {},
	"id_token":         {},
	"secret":           {},
	"secret_key":       {},
	"secretkey":        {},
	"client_secret":    {},
	"clientsecret":     {},
	"private_key":      {},
	"privatekey":       {},
	"api_key":          {},
	"apikey":           {},
	"raw_key":          {},
	"rawkey":           {},
	"passphrase":       {},
	"authorization":    {},
	"cookie":           {},
	"jwt_secret":       {},
	"jwtsecret":        {},
	"dsn":              {},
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

			rawBody, bodyTruncated := readAndRestoreBody(r)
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
			userAgent := truncateUTF8(r.UserAgent(), 512)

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
					Email:      truncateUTF8(email, 254),
					Event:      authEvent,
					Status:     status,
					ClientIp:   clientIP,
					UserAgent:  userAgent,
					FailReason: truncateUTF8(failReason, 512),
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
				Action:       deriveAction(r.Method, r.URL.Path),
				Method:       r.Method,
				Path:         r.URL.Path,
				Query:        truncateUTF8(r.URL.RawQuery, 512),
				StatusCode:   safeStatusCode(rec.statusCode),
				LatencyMs:    time.Since(start).Milliseconds(),
				ClientIp:     clientIP,
				UserAgent:    userAgent,
				RequestBody:  sanitizeRequestBody(rawBody, bodyTruncated),
				ErrorMessage: truncateUTF8(errMsg, 512),
				CreatedAt:    time.Now().UTC(),
			})
		})
	}
}

type responseCapture struct {
	http.ResponseWriter
	statusCode  int
	wroteHeader bool
	body        bytes.Buffer
}

func (w *responseCapture) WriteHeader(code int) {
	if !w.wroteHeader {
		w.statusCode = code
		w.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *responseCapture) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.statusCode = http.StatusOK
		w.wroteHeader = true
	}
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

func deriveAction(method, path string) string {
	trimmed := strings.TrimSuffix(path, "/")
	switch {
	case strings.HasSuffix(trimmed, "/batch-delete"):
		return "delete"
	case strings.HasSuffix(trimmed, "/batch-status"):
		return "update"
	case strings.HasSuffix(trimmed, "/revoke"):
		return "revoke"
	}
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

type restoredReadCloser struct {
	io.Reader
	closer io.Closer
}

func (rc *restoredReadCloser) Close() error {
	return rc.closer.Close()
}

func readAndRestoreBody(r *http.Request) ([]byte, bool) {
	if r.Body == nil {
		return nil, false
	}
	origBody := r.Body
	data, err := io.ReadAll(io.LimitReader(origBody, maxCapturedRequestBytes+1))
	if err != nil {
		// Restore whatever bytes were already read before the error.
		r.Body = &restoredReadCloser{
			Reader: io.MultiReader(bytes.NewReader(data), origBody),
			closer: origBody,
		}
		return nil, true
	}
	// Restore the full unread remainder and preserve Close() semantics for downstream handlers.
	r.Body = &restoredReadCloser{
		Reader: io.MultiReader(bytes.NewReader(data), origBody),
		closer: origBody,
	}
	if len(data) > maxCapturedRequestBytes {
		return data[:maxCapturedRequestBytes], true
	}
	return data, false
}

func sanitizeRequestBody(raw []byte, truncated bool) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return ""
	}
	if truncated {
		return redactedUnparsableBodyText
	}
	var payload any
	if err := json.Unmarshal(trimmed, &payload); err == nil {
		scrubSensitive(payload)
		if encoded, err := json.Marshal(payload); err == nil {
			return truncateUTF8(string(encoded), maxStoredRequestBytes)
		}
	}
	// Never persist raw unparsable payloads (e.g. form-urlencoded or malformed JSON)
	// because sensitive fields cannot be reliably scrubbed.
	return redactedUnparsableBodyText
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
		ID   string `json:"id"`
		User *struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil
	}
	rawID := body.ID
	if body.User != nil && body.User.ID != "" {
		rawID = body.User.ID
	}
	if rawID == "" {
		return nil
	}
	id, err := uuid.Parse(rawID)
	if err != nil {
		return nil
	}
	return &id
}

func truncateUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "\ufffd")
	}
	if len(s) <= maxBytes {
		return s
	}
	i := maxBytes
	for i > 0 && !utf8.RuneStart(s[i]) {
		i--
	}
	return s[:i]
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
