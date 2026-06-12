package auth

import "errors"

var (
	ErrInvalidCredentials   = errors.New("invalid username or password")
	ErrAccountLocked        = errors.New("account is locked due to too many failed attempts")
	ErrMaxSessionsExceeded  = errors.New("maximum active sessions exceeded")
	ErrUserNotFound         = errors.New("user not found")
	ErrInvalidRefreshToken  = errors.New("invalid or expired refresh token")
	ErrRefreshTokenExpired  = errors.New("refresh token has expired")
	ErrUnauthorized         = errors.New("unauthorized")
	ErrForbidden            = errors.New("forbidden: insufficient permissions")
	ErrSessionRevoked       = errors.New("session has been revoked")
	ErrTokenBlacklisted     = errors.New("token is blacklisted")
	ErrUserAlreadyExists    = errors.New("user with this username or email already exists")
	ErrWeakPassword         = errors.New("password does not meet security requirements")
	ErrInternal             = errors.New("internal server error")
)
