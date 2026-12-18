package apperr_test

import (
	"errors"
	"net/http"
	"testing"

	"tianshu/server/internal/platform/apperr"
)

func TestAppErrorWrapAndAs(t *testing.T) {
	root := errors.New("connection reset")
	err := apperr.NotFound("", "item not found").WithCause(root)

	if err.HTTPStatus != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", err.HTTPStatus)
	}
	if err.Code != apperr.CodeNotFound {
		t.Fatalf("expected code %s, got %s", apperr.CodeNotFound, err.Code)
	}
	if !errors.Is(err, root) {
		t.Fatal("expected errors.Is to match wrapped cause")
	}

	extracted, ok := apperr.As(err)
	if !ok || extracted.Code != apperr.CodeNotFound {
		t.Fatalf("expected apperr.As to extract AppError, got ok=%v err=%v", ok, extracted)
	}
}

func TestMethodNotAllowedAndPayloadTooLargeConstructors(t *testing.T) {
	methodErr := apperr.MethodNotAllowed("", "method not allowed")
	if methodErr.HTTPStatus != http.StatusMethodNotAllowed || methodErr.Code != apperr.CodeMethodNotAllowed {
		t.Fatalf("unexpected 405 error: %+v", methodErr)
	}
	largeErr := apperr.PayloadTooLarge("", "too large")
	if largeErr.HTTPStatus != http.StatusRequestEntityTooLarge || largeErr.Code != apperr.CodePayloadTooLarge {
		t.Fatalf("unexpected 413 error: %+v", largeErr)
	}
}

func TestValidationFailed(t *testing.T) {
	err := apperr.ValidationFailed([]apperr.FieldDetail{
		{Field: "email", Tag: "email"},
	})
	if err.HTTPStatus != http.StatusUnprocessableEntity {
		t.Fatalf("expected status 422, got %d", err.HTTPStatus)
	}
	if len(err.Details) != 1 || err.Details[0].Field != "email" {
		t.Fatalf("unexpected details: %+v", err.Details)
	}
}
