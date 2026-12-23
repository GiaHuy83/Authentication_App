package memory

import "context"

func consentKey(userID, clientID string) string {
	return userID + "|" + clientID
}

func (s *Store) HasUserConsent(_ context.Context, userID, clientID string, scopes []string) (bool, error) {
	if userID == "" || clientID == "" {
		return false, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	granted, ok := s.consents[consentKey(userID, clientID)]
	if !ok {
		return false, nil
	}
	for _, sc := range scopes {
		if !granted[sc] {
			return false, nil
		}
	}
	return true, nil
}

func (s *Store) SaveUserConsent(_ context.Context, userID, clientID string, scopes []string) error {
	if userID == "" || clientID == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	k := consentKey(userID, clientID)
	if s.consents[k] == nil {
		s.consents[k] = make(map[string]bool)
	}
	for _, sc := range scopes {
		s.consents[k][sc] = true
	}
	return nil
}
