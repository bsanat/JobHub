package auth

import (
	"context"
	"strings"
)

// LocalEmailTokenPrefix marks registration tokens accepted only by LocalEmailVerifier.
const LocalEmailTokenPrefix = "local-dev:"

// LocalEmailVerifier treats the email inside a "local-dev:<email>" token as verified.
// It is wired only for APP_ENV=development against a loopback jobhub_*_poc_* database
// without Neon Auth, so local registration works without a real inbox.
type LocalEmailVerifier struct{}

func (LocalEmailVerifier) VerifyEmail(_ context.Context, token string) (OAuthIdentity, error) {
	email, ok := strings.CutPrefix(token, LocalEmailTokenPrefix)
	if !ok || strings.TrimSpace(email) == "" {
		return OAuthIdentity{}, ErrEmailVerificationInvalid
	}
	return OAuthIdentity{Email: email}, nil
}
