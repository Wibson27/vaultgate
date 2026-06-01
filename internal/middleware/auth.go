package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

// claimsKey is the context key for storing validated JWT claims.
type claimsKey struct{}

// Auth returns a middleware that validates JWT tokens from the
// Authorization header. Requests to paths in skipPaths bypass
// authentication entirely (e.g. health checks).
//
// The JWT must:
//   - be in the "Authorization: Bearer <token>" header
//   - be signed with HMAC-SHA256 using the provided secret
//   - not be expired (exp claim checked automatically by jwt.Parse)
//
// On success, the parsed claims are stored in the request context
// for downstream handlers to read via GetClaims.
//
// On failure, the middleware responds with 401 Unauthorized and
// never calls the next handler — the request is rejected at the
// gateway before reaching any downstream service.
//
// Why HMAC-SHA256 (HS256)?
// The JWT has three parts: header.payload.signature.
// HMAC-SHA256 computes: HMAC(SHA256, secret, header + "." + payload).
// Verification: recompute the HMAC with the same secret on the received
// header.payload, then compare with the received signature in constant
// time (crypto/hmac.Equal). If they match, the token was created by
// someone who knows the secret and hasn't been tampered with.
//
// This is a symmetric scheme — same key signs and verifies. Suitable
// for a gateway that both issues and validates tokens (or shares the
// secret with the issuer). For multi-party systems where the issuer
// and verifier are separate services run by different teams, RSA/ECDSA
// (asymmetric) is better — the issuer holds the private key, verifiers
// only need the public key.
func Auth(secret string, skipPaths []string) func(http.Handler) http.Handler {
	// Pre-build a set for O(1) path lookup instead of iterating the
	// slice on every request.
	skip := make(map[string]struct{}, len(skipPaths))
	for _, p := range skipPaths {
		skip[p] = struct{}{}
	}

	secretBytes := []byte(secret)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Check if this path is exempt from auth.
			if _, ok := skip[r.URL.Path]; ok {
				next.ServeHTTP(w, r)
				return
			}

			// Extract token from "Authorization: Bearer <token>".
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" {
				unauthorized(w, "missing authorization header")
				return
			}

			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				unauthorized(w, "invalid authorization format")
				return
			}

			tokenString := parts[1]

			// Parse and validate the token.
			// jwt.Parse does three things:
			// 1. Base64-decodes header and payload
			// 2. Calls our keyFunc to get the signing key
			// 3. Verifies the signature and checks exp/nbf/iat claims
			token, err := jwt.Parse(tokenString, func(t *jwt.Token) (any, error) {
				// keyFunc is called with the parsed (but unverified) token.
				// We check the signing method here to prevent algorithm
				// confusion attacks: an attacker could craft a token with
				// alg:"none" or alg:"RS256" using the HMAC secret as a
				// public key. Requiring HS256 blocks this.
				if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
					return nil, jwt.ErrSignatureInvalid
				}
				return secretBytes, nil
			})
			if err != nil || !token.Valid {
				unauthorized(w, "invalid token")
				return
			}

			// Extract claims and store in context.
			claims, ok := token.Claims.(jwt.MapClaims)
			if !ok {
				unauthorized(w, "invalid claims")
				return
			}

			ctx := context.WithValue(r.Context(), claimsKey{}, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// GetClaims extracts JWT claims from the request context.
// Returns nil if no claims are present (request wasn't authenticated).
func GetClaims(ctx context.Context) jwt.MapClaims {
	claims, _ := ctx.Value(claimsKey{}).(jwt.MapClaims)
	return claims
}

func unauthorized(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	w.Write([]byte(`{"error":"unauthorized","message":"` + msg + `"}`))
}
