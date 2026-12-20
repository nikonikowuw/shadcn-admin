package sysconfig

import (
	"errors"

	"tianshu/server/internal/platform/apperr"
)

// Sysconfig module semantic error codes.
const (
	CodeConfigNotFound           = "CONFIG_NOT_FOUND"
	CodeConfigAlreadyExists      = "CONFIG_ALREADY_EXISTS"
	CodeConfigValueInvalid       = "CONFIG_VALUE_INVALID"
	CodeConfigSystemImmutable    = "CONFIG_SYSTEM_IMMUTABLE"
	CodeConfigSensitivePublic    = "CONFIG_SENSITIVE_PUBLIC"
	CodeSiteLogoNotFound         = "CONFIG_LOGO_NOT_FOUND"
	CodeSiteLogoMissing          = "CONFIG_LOGO_MISSING"
	CodeSiteLogoTooLarge         = "CONFIG_LOGO_TOO_LARGE"
	CodeSiteLogoInvalidMultipart = "CONFIG_LOGO_INVALID_MULTIPART"
	CodeDictTypeNotFound         = "DICT_TYPE_NOT_FOUND"
	CodeDictTypeAlreadyExists    = "DICT_TYPE_ALREADY_EXISTS"
	CodeDictTypeSystemImmutable  = "DICT_TYPE_SYSTEM_IMMUTABLE"
	CodeDictItemNotFound         = "DICT_ITEM_NOT_FOUND"
	CodeDictItemAlreadyExists    = "DICT_ITEM_ALREADY_EXISTS"
	CodeDictItemSystemImmutable  = "DICT_ITEM_SYSTEM_IMMUTABLE"
)

// Allowed value types and statuses.
const (
	ValueTypeString  = "string"
	ValueTypeNumber  = "number"
	ValueTypeBoolean = "boolean"
	ValueTypeJSON    = "json"

	StatusActive   = "active"
	StatusDisabled = "disabled"
)

func errConfigNotFound() *apperr.AppError {
	return apperr.NotFound(CodeConfigNotFound, "configuration entry was not found")
}

func errConfigAlreadyExists() *apperr.AppError {
	return apperr.Conflict(CodeConfigAlreadyExists, "configuration key already exists")
}

func errConfigValueInvalid(reason string) *apperr.AppError {
	return apperr.BadRequest(CodeConfigValueInvalid, reason)
}

func errConfigSystemImmutable() *apperr.AppError {
	return apperr.Forbidden(CodeConfigSystemImmutable, "system configuration cannot be deleted or have its type changed")
}

func errConfigSensitivePublic() *apperr.AppError {
	return apperr.BadRequest(CodeConfigSensitivePublic, "sensitive configuration keys cannot be exposed publicly")
}

func errSiteLogoNotFound() *apperr.AppError {
	return apperr.NotFound(CodeSiteLogoNotFound, "custom site logo is not configured")
}

func errSiteLogoMissing() *apperr.AppError {
	return apperr.BadRequest(CodeSiteLogoMissing, "please select a logo image to upload")
}

func errSiteLogoTooLarge() *apperr.AppError {
	return apperr.New(413, CodeSiteLogoTooLarge, "logo image exceeds maximum allowed size")
}

func errSiteLogoInvalidMultipart(cause error) *apperr.AppError {
	return apperr.BadRequest(CodeSiteLogoInvalidMultipart, "invalid multipart logo upload").WithCause(cause)
}

func errDictTypeNotFound() *apperr.AppError {
	return apperr.NotFound(CodeDictTypeNotFound, "dictionary type was not found")
}

func errDictTypeAlreadyExists() *apperr.AppError {
	return apperr.Conflict(CodeDictTypeAlreadyExists, "dictionary type code already exists")
}

func errDictTypeSystemImmutable() *apperr.AppError {
	return apperr.Forbidden(CodeDictTypeSystemImmutable, "system dictionary type cannot be deleted or disabled")
}

func errDictItemNotFound() *apperr.AppError {
	return apperr.NotFound(CodeDictItemNotFound, "dictionary item was not found")
}

func errDictItemAlreadyExists() *apperr.AppError {
	return apperr.Conflict(CodeDictItemAlreadyExists, "dictionary item value already exists under this type")
}

func errDictItemSystemImmutable() *apperr.AppError {
	return apperr.Forbidden(CodeDictItemSystemImmutable, "system dictionary item cannot be deleted, disabled, or have its value changed")
}

func isAppErrCode(err error, code string) bool {
	var appErr *apperr.AppError
	return errors.As(err, &appErr) && appErr.Code == code
}
