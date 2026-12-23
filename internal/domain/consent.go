package domain

import "context"

// ConsentStore is an optional Storage capability that remembers one-time user
// approval per (user_id, client_id) so returning users are not prompted on every login.
type ConsentStore interface {
	HasUserConsent(ctx context.Context, userID, clientID string, scopes []string) (bool, error)
	SaveUserConsent(ctx context.Context, userID, clientID string, scopes []string) error
}
