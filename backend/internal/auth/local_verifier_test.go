package auth

import (
	"context"
	"errors"
	"testing"
)

func TestLocalEmailVerifier(t *testing.T) {
	identity, err := LocalEmailVerifier{}.VerifyEmail(context.Background(), "local-dev:User@Example.com")
	if err != nil || identity.Email != "User@Example.com" {
		t.Fatalf("got %+v, %v", identity, err)
	}
	for _, token := range []string{"", "local-dev:", "local-dev:  ", "neon-jwt-token"} {
		if _, err := (LocalEmailVerifier{}).VerifyEmail(context.Background(), token); !errors.Is(err, ErrEmailVerificationInvalid) {
			t.Fatalf("token %q: expected invalid, got %v", token, err)
		}
	}
}
