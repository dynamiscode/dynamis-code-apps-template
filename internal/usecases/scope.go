package usecases

import (
	"context"
	"fmt"
	"strings"
)

// VerifiedToken identifies a capability token that an authentication boundary
// verified before kernel execution. Subject is a stable non-secret identifier
// (for example an invitation id or public intake form id); never store the raw
// token secret here.
type VerifiedToken struct {
	Kind    string
	Subject string
}

type verifiedTokenKey struct{}

// WithVerifiedToken attaches a verified capability-token context for a
// ScopeToken use case. Callers at the transport boundary must verify the token
// before attaching it.
func WithVerifiedToken(ctx context.Context, token VerifiedToken) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, verifiedTokenKey{}, token)
}

// VerifiedTokenFromContext returns the verified capability token attached by
// WithVerifiedToken.
func VerifiedTokenFromContext(ctx context.Context) (VerifiedToken, bool) {
	if ctx == nil {
		return VerifiedToken{}, false
	}
	token, ok := ctx.Value(verifiedTokenKey{}).(VerifiedToken)
	return token, ok
}

// tokenScopeContext enforces the ScopeToken contract: the descriptor declares
// a token kind, the context carries a verified token of that kind with a
// concrete subject, and no workspace actor is consulted.
func tokenScopeContext(ctx context.Context, descriptor *Descriptor) (VerifiedToken, error) {
	if descriptor == nil || strings.TrimSpace(descriptor.TokenKind) == "" {
		return VerifiedToken{}, fmt.Errorf("%w: token scope requires a declared token kind", ErrForbidden)
	}
	token, ok := VerifiedTokenFromContext(ctx)
	if !ok || strings.TrimSpace(token.Kind) == "" || token.Kind != descriptor.TokenKind || strings.TrimSpace(token.Subject) == "" {
		return VerifiedToken{}, fmt.Errorf("%w: verified %s token context is required", ErrForbidden, descriptor.TokenKind)
	}
	return token, nil
}
