package service

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"dex-auth/internal/crypto"
	"dex-auth/internal/domain"
)

// VerifyActiveJWT verifies an RS256 JWT's cryptographic signature, expiration,
// Redis per-token jti blacklist, and Redis per-user global revocation timestamp.
func (s *AuthService) VerifyActiveJWT(ctx context.Context, rawJWT string) (map[string]any, error) {
	keys, err := s.store.GetKeys(ctx)
	if err != nil {
		return nil, err
	}
	claims, err := crypto.VerifyRS256(rawJWT, keys, s.opts.Now())
	if err != nil {
		return nil, err
	}

	// 1. Check per-JWT jti blacklist in Redis.
	if jti, ok := claims["jti"].(string); ok && jti != "" {
		blacklisted, err := s.revocation.IsJWTBlacklisted(ctx, jti)
		if err != nil {
			return nil, err
		}
		if blacklisted {
			return nil, errors.New("token has been revoked")
		}
	}

	// 2. Check global user logout cutoff (revoked_before) in Redis.
	if uid, ok := claims["uid"].(string); ok && uid != "" {
		cutoff, err := s.revocation.GetUserRevokedBefore(ctx, uid)
		if err != nil {
			return nil, err
		}
		if !cutoff.IsZero() {
			if iatRaw, ok := claims["iat"].(float64); ok {
				if int64(iatRaw) <= cutoff.Unix() {
					return nil, errors.New("user session has been globally revoked")
				}
			}
		}
	}

	return claims, nil
}

// RevokeToken implements RFC 7009 OAuth 2.0 Token Revocation.
// Supports both refresh tokens (deleted from Storage + untracked in Redis)
// and JWT access/ID tokens (blacklisted by jti in Redis with remaining TTL).
func (s *AuthService) RevokeToken(ctx context.Context, clientID, clientSecret, token, tokenTypeHint string) error {
	client, err := s.authenticateClient(ctx, clientID, clientSecret)
	if err != nil {
		return err
	}
	if token == "" {
		return domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "missing token parameter")
	}

	// Try refresh token first if hinted or if token is not a 3-part JWT.
	isJWT := strings.Count(token, ".") == 2
	if tokenTypeHint == "refresh_token" || !isJWT {
		if rtID, rtSecret, err := decodeRefreshToken(token); err == nil {
			rt, err := s.store.GetRefreshToken(ctx, rtID)
			if err == nil && rt.ClientID == client.ID &&
				(crypto.ConstantTimeEqual(rt.Token, rtSecret) || crypto.ConstantTimeEqual(rt.ObsoleteToken, rtSecret)) {
				_ = s.store.DeleteRefreshToken(ctx, rt.ID)
				_ = s.revocation.UntrackUserRefreshToken(ctx, rt.Claims.UserID, rt.ID)
				_ = s.removeOfflineSessionRef(ctx, rt.Claims.UserID, rt.ConnectorID, rt.ClientID)
				s.audit.Event(ctx, "token.revoked",
					slog.String("token_type", "refresh_token"),
					slog.String("client_id", client.ID),
					slog.String("user_id", rt.Claims.UserID),
					slog.String("refresh_token_id", rt.ID),
				)
			}
			return nil
		}
	}

	// Otherwise handle JWT (access_token / id_token) blacklisting in Redis.
	if isJWT {
		keys, err := s.store.GetKeys(ctx)
		if err != nil {
			return nil
		}
		claims, err := crypto.VerifyRS256(token, keys, s.opts.Now())
		if err != nil {
			// Per RFC 7009 section 2.2, invalid/expired tokens still return 200 OK.
			return nil
		}
		jti, _ := claims["jti"].(string)
		if jti != "" {
			ttl := s.opts.IDTokensValidFor
			if expRaw, ok := claims["exp"].(float64); ok {
				remaining := time.Until(time.Unix(int64(expRaw), 0))
				if s.opts.Now != nil {
					remaining = time.Unix(int64(expRaw), 0).Sub(s.opts.Now())
				}
				if remaining > 0 {
					ttl = remaining
				} else {
					ttl = time.Second
				}
			}
			if err := s.revocation.BlacklistJWT(ctx, jti, ttl); err != nil {
				return err
			}
			s.audit.Event(ctx, "token.revoked",
				slog.String("token_type", "jwt"),
				slog.String("client_id", client.ID),
				slog.String("jti", jti),
			)
			s.webhooks.Emit("token.revoked", map[string]any{
				"token_type": "jwt",
				"client_id":  client.ID,
				"jti":        jti,
			})
			return nil
		}
	}

	return nil
}

// IntrospectToken implements RFC 7662 OAuth 2.0 Token Introspection.
// Checks cryptographic validity, expiration, Redis JWT blacklist, global user revocation,
// and active refresh tokens in storage.
func (s *AuthService) IntrospectToken(ctx context.Context, clientID, clientSecret, token string) (domain.TokenIntrospectionResponse, error) {
	if _, err := s.authenticateClient(ctx, clientID, clientSecret); err != nil {
		return domain.TokenIntrospectionResponse{}, err
	}
	if token == "" {
		return domain.TokenIntrospectionResponse{Active: false}, nil
	}

	// 1. Check JWT (access_token / id_token).
	if strings.Count(token, ".") == 2 {
		claims, err := s.VerifyActiveJWT(ctx, token)
		if err != nil {
			return domain.TokenIntrospectionResponse{Active: false}, nil
		}
		resp := domain.TokenIntrospectionResponse{
			Active:    true,
			TokenType: "Bearer",
			Aud:       claims["aud"],
		}
		if v, ok := claims["sub"].(string); ok {
			resp.Sub = v
		}
		if v, ok := claims["iss"].(string); ok {
			resp.Iss = v
		}
		if v, ok := claims["jti"].(string); ok {
			resp.Jti = v
		}
		if v, ok := claims["client_id"].(string); ok {
			resp.ClientID = v
		}
		if v, ok := claims["scope"].(string); ok {
			resp.Scope = v
		}
		if v, ok := claims["email"].(string); ok {
			resp.Email = v
		}
		if v, ok := claims["name"].(string); ok {
			resp.Username = v
		}
		if v, ok := claims["exp"].(float64); ok {
			resp.Exp = int64(v)
		}
		if v, ok := claims["iat"].(float64); ok {
			resp.Iat = int64(v)
		}
		if rawGroups, ok := claims["groups"].([]any); ok {
			for _, g := range rawGroups {
				if gs, ok := g.(string); ok {
					resp.Groups = append(resp.Groups, gs)
				}
			}
		}
		if rawPerms, ok := claims["permissions"].([]any); ok {
			for _, p := range rawPerms {
				if ps, ok := p.(string); ok {
					resp.Permissions = append(resp.Permissions, ps)
				}
			}
		}
		return resp, nil
	}

	// 2. Check Refresh Token.
	rtID, rtSecret, err := decodeRefreshToken(token)
	if err != nil {
		return domain.TokenIntrospectionResponse{Active: false}, nil
	}
	rt, err := s.store.GetRefreshToken(ctx, rtID)
	if err != nil || !crypto.ConstantTimeEqual(rt.Token, rtSecret) {
		return domain.TokenIntrospectionResponse{Active: false}, nil
	}
	now := s.opts.Now()
	if s.opts.RefreshTokenAbsoluteLife > 0 && now.Sub(rt.CreatedAt) > s.opts.RefreshTokenAbsoluteLife {
		return domain.TokenIntrospectionResponse{Active: false}, nil
	}
	return domain.TokenIntrospectionResponse{
		Active:    true,
		TokenType: "refresh_token",
		ClientID:  rt.ClientID,
		Sub:       crypto.EncodeSubject(rt.Claims.UserID, rt.ConnectorID),
		Username:  rt.Claims.Username,
		Email:     rt.Claims.Email,
		Scope:     strings.Join(rt.Scopes, " "),
		Iss:       s.opts.Issuer,
		Iat:       rt.CreatedAt.Unix(),
		Groups:    rt.Claims.Groups,
	}, nil
}

// Logout revokes the caller's current access token in Redis, and when allDevices is true
// triggers global session revocation across all devices/clients for that user.
func (s *AuthService) Logout(ctx context.Context, bearerToken string, allDevices bool) error {
	claims, err := s.VerifyActiveJWT(ctx, bearerToken)
	if err != nil {
		return domain.NewOAuthError(http.StatusUnauthorized, domain.ErrCodeInvalidGrant, err.Error())
	}

	if allDevices {
		if uid, ok := claims["uid"].(string); ok && uid != "" {
			_, err := s.RevokeAllUserSessions(ctx, uid)
			return err
		}
	}

	if jti, ok := claims["jti"].(string); ok && jti != "" {
		ttl := s.opts.IDTokensValidFor
		if expRaw, ok := claims["exp"].(float64); ok {
			remaining := time.Unix(int64(expRaw), 0).Sub(s.opts.Now())
			if remaining > 0 {
				ttl = remaining
			}
		}
		return s.revocation.BlacklistJWT(ctx, jti, ttl)
	}
	return nil
}

// RevokeAllUserSessions performs a global logout for userID:
// 1. Sets Redis user:revoked_before:<userID> = now (immediately invalidates all active JWTs).
// 2. Deletes every active RefreshToken belonging to userID from Storage and clears Redis index.
func (s *AuthService) RevokeAllUserSessions(ctx context.Context, userID string) (int, error) {
	if userID == "" {
		return 0, errors.New("user_id is required")
	}
	now := s.opts.Now()
	if err := s.revocation.RevokeUserTokensBefore(ctx, userID, now, s.opts.IDTokensValidFor); err != nil {
		return 0, err
	}

	revokedCount := 0
	// Fast path: delete all refresh tokens tracked in Redis Set.
	trackedIDs, _ := s.revocation.ListUserRefreshTokenIDs(ctx, userID)
	seen := make(map[string]struct{}, len(trackedIDs))
	for _, id := range trackedIDs {
		seen[id] = struct{}{}
		if err := s.store.DeleteRefreshToken(ctx, id); err == nil {
			revokedCount++
		}
	}

	// Fallback scan in case any refresh token existed before Redis tracking.
	if all, err := s.store.ListRefreshTokens(ctx); err == nil {
		for _, rt := range all {
			if rt.Claims.UserID != userID {
				continue
			}
			if _, ok := seen[rt.ID]; !ok {
				if err := s.store.DeleteRefreshToken(ctx, rt.ID); err == nil {
					revokedCount++
				}
			}
			_ = s.removeOfflineSessionRef(ctx, userID, rt.ConnectorID, rt.ClientID)
		}
	}

	_ = s.revocation.ClearUserRefreshTokens(ctx, userID)
	s.audit.Event(ctx, "session.global_logout",
		slog.String("user_id", userID),
		slog.Int("revoked_refresh_tokens", revokedCount),
	)
	s.webhooks.Emit("session.global_logout", map[string]any{
		"user_id":                userID,
		"revoked_refresh_tokens": revokedCount,
	})
	return revokedCount, nil
}

// BlacklistJWTByID directly blacklists a JWT ID (jti) in Redis.
func (s *AuthService) BlacklistJWTByID(ctx context.Context, jti string, ttl time.Duration) error {
	if jti == "" {
		return errors.New("jti is required")
	}
	if ttl <= 0 {
		ttl = s.opts.IDTokensValidFor
	}
	return s.revocation.BlacklistJWT(ctx, jti, ttl)
}

// ReadyCheck verifies the revocation store (Redis) is reachable.
func (s *AuthService) ReadyCheck(ctx context.Context) error {
	return s.revocation.Ping(ctx)
}

func (s *AuthService) removeOfflineSessionRef(ctx context.Context, userID, connID, clientID string) error {
	if userID == "" || connID == "" || clientID == "" {
		return nil
	}
	return s.store.UpsertOfflineSession(ctx, userID, connID, func(sess domain.OfflineSession) (domain.OfflineSession, error) {
		delete(sess.Refresh, clientID)
		return sess, nil
	})
}
