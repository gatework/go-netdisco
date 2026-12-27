package netdisco

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode"
)

// Auth manages credentials and cookie-backed sessions.
type Auth struct{ client *Client }

// LoginOptions are sent on credential exchange. Permanent is a request, not a
// guarantee; the returned Token records what the server actually granted.
type LoginOptions struct {
	Permanent bool   `json:"permanent,omitzero"`
	TokenACL  string `json:"token_acl,omitzero"`
}

// Token is returned by login and issuance. Treat APIKey as a secret.
type Token struct {
	APIKey    string `json:"api_key"`
	Username  string `json:"username,omitzero"`
	Permanent bool   `json:"permanent"`
	TokenACL  string `json:"token_acl,omitzero"`
}

func validateAPIKey(key string) error {
	if strings.TrimSpace(key) == "" || strings.IndexFunc(key, unicode.IsControl) >= 0 {
		return errors.New("netdisco: nonempty api key without control characters required")
	}
	return nil
}

// Login renews the configured credentials' token. Concurrent logins share an
// exchange. Failure never returns or publishes a partially decoded token.
func (a *Auth) Login(ctx context.Context) (Token, error) {
	if a == nil || a.client == nil {
		return Token{}, errNoClient
	}
	if ctx == nil {
		return Token{}, invalidArgument("nil context")
	}
	ctx, cancel := context.WithTimeout(ctx, a.client.timeout)
	defer cancel()
	session, err := a.client.login(ctx, a.client.authentication(), true)
	if err != nil {
		return Token{}, authFailure(err)
	}
	return session.token, nil
}

// Logout ends the local session on a valid acknowledgement. Netdisco
// 2.117002 may leave the remote token valid. Use Users.RevokeToken for
// administrative revocation. Credentials remain configured for lazy login.
// Serialize Logout with data calls when ordered shutdown is required.
func (a *Auth) Logout(ctx context.Context) error {
	if a == nil || a.client == nil {
		return errNoClient
	}
	if ctx == nil {
		return invalidArgument("nil context")
	}
	c := a.client
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	next, err := c.newSession()
	if err != nil {
		return err
	}
	current := c.authentication()
	// Send the current cookies without letting a failed logout overwrite them.
	outgoing := *current
	outgoing.http.Jar = readOnlyJar{current.http.Jar}
	// A reused HTTP/1 connection can cause net/http to replay a GET if the
	// server closes it before replying. Logout changes state, so give it a
	// fresh pool without disturbing other users of the original transport.
	transport := outgoing.http.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	if base, ok := transport.(*http.Transport); ok {
		once := base.Clone()
		once.DisableKeepAlives = true
		outgoing.http.Transport = once
		defer once.CloseIdleConnections()
	}
	spec := requestSpec{method: http.MethodGet, path: "/logout"}
	var ack emptyAck
	if _, err := c.request(ctx, &outgoing, spec, &ack); err != nil {
		return err
	}
	c.auth.mu.Lock()
	if c.auth.current == current {
		c.auth.current = next
	}
	c.auth.mu.Unlock()
	return nil
}
