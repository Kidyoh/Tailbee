package auth

import (
	"context"
	"errors"
	"time"

	"github.com/kidyoh/tailbee/internal/storage"
)

// linkTTL is how long a sign-in link works.
const linkTTL = 5 * time.Minute

// ErrBadLink means a sign-in link is unknown, used or expired.
var ErrBadLink = errors.New("this sign-in link has expired")

// NewLinkCode returns a one-time code that signs a browser in as the first admin. It is
// only handed out on the machine itself (tailbee and tailbee run), so nobody types a
// password to look at their own computer's logs.
func (s *Service) NewLinkCode() string {
	code := randomToken(24)
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.links == nil {
		s.links = map[string]time.Time{}
	}
	for k, exp := range s.links {
		if now.After(exp) {
			delete(s.links, k)
		}
	}
	s.links[string(hashToken(code))] = now.Add(linkTTL)
	return code
}

// RedeemLink exchanges a code for a session token. A code works once.
func (s *Service) RedeemLink(ctx context.Context, code, ip, ua string) (string, error) {
	key := string(hashToken(code))
	s.mu.Lock()
	exp, ok := s.links[key]
	delete(s.links, key)
	s.mu.Unlock()
	if !ok || s.now().After(exp) {
		return "", ErrBadLink
	}
	users, err := s.store.Users(ctx)
	if err != nil {
		return "", err
	}
	for i := range users {
		if users[i].Role == storage.RoleAdmin && !users[i].Disabled {
			return s.newSession(ctx, &users[i], ip, ua)
		}
	}
	return "", ErrBadLink
}
