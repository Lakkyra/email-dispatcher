package dispatcher

import (
	"net/textproto"
	"strings"
)

type ErrorClassification string

const (
	ErrorPermanent ErrorClassification = "permanent" // Hard bounce, bad address -> do not retry
	ErrorTransient ErrorClassification = "transient" // Soft bounce, network glitch, busy -> retry with backoff
)

// ClassifySMTPError determines if an error is permanent or transient.
func ClassifySMTPError(err error) ErrorClassification {
	if err == nil {
		return ""
	}

	// Check for textproto.Error (which net/smtp returns)
	if protoErr, ok := err.(*textproto.Error); ok {
		if protoErr.Code >= 500 && protoErr.Code < 600 {
			return ErrorPermanent
		}
		if protoErr.Code >= 400 && protoErr.Code < 500 {
			return ErrorTransient
		}
	}

	errMsg := strings.ToLower(err.Error())

	// Permanent indicators
	permanentKeywords := []string{
		"550", "551", "552", "553", "554",
		"invalid address",
		"no such user",
		"mailbox not found",
		"recipient rejected",
		"address rejected",
		"syntax error",
		"bad recipient",
	}
	for _, kw := range permanentKeywords {
		if strings.Contains(errMsg, kw) {
			return ErrorPermanent
		}
	}

	// Transient indicators
	transientKeywords := []string{
		"421", "450", "451", "452",
		"connection refused",
		"timeout",
		"deadline exceeded",
		"reset by peer",
		"temporarily deferred",
		"service unavailable",
		"try again",
		"rate limit",
		"too many connections",
	}
	for _, kw := range transientKeywords {
		if strings.Contains(errMsg, kw) {
			return ErrorTransient
		}
	}

	// Default unknown errors to transient to allow retry attempts
	return ErrorTransient
}
