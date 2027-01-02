package netdisco

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"sync"
)

// Session identity is the generation. Tokens and HTTP configuration are
// immutable after publication. In-flight calls can update only their own jar.
type authSession struct {
	token Token
	http  http.Client
}

type readOnlyJar struct{ http.CookieJar }

func (readOnlyJar) SetCookies(*url.URL, []*http.Cookie) {}

type authState struct {
	// mu protects current, flight and its waiter state. Network I/O never holds mu.
	mu      sync.Mutex
	current *authSession
	flight  *loginFlight
}

type loginFlight struct {
	dispatched bool
	generation *authSession
	done       chan struct{}
	cancel     context.CancelFunc
	waiters    map[<-chan struct{}]struct{}
	session    *authSession
	err        error
}

// Each caller has its own timeout context. Its Done channel can close before
// wait reacquires the lock, so a waiter count alone cannot authorize renewal.
// Call with authState.mu held.
func (f *loginFlight) hasWaiter() bool {
	for done := range f.waiters {
		select {
		case <-done:
		default:
			return true
		}
	}
	return false
}

// Order the handoff to the transport against the last caller leaving.
// No I/O runs under the session lock.
func (s *authState) beginLogin(f *loginFlight) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != f.generation || !f.hasWaiter() {
		return false
	}
	f.dispatched = true
	return true
}

func (c *Client) newSession() (*authSession, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("netdisco: create cookie jar: %w", err)
	}
	session := &authSession{http: *c.httpClient}
	session.http.Jar = jar
	return session, nil
}

func (c *Client) authentication() *authSession {
	c.auth.mu.Lock()
	defer c.auth.mu.Unlock()
	return c.auth.current
}

func (c *Client) login(ctx context.Context, observed *authSession, force bool) (*authSession, error) {
	if c.username == "" {
		return nil, invalidArgument("login requires credentials")
	}
	state := &c.auth
	for {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("netdisco: login canceled: %w", err)
		}
		state.mu.Lock()
		current := state.current
		if current.token.APIKey != "" && (!force || current != observed) {
			state.mu.Unlock()
			return current, nil
		}
		flight := state.flight
		// Logout can replace the session while an earlier login is still
		// running. Wait for it to finish without joining its result.
		if flight != nil && (flight.generation != current || !flight.hasWaiter()) {
			state.mu.Unlock()
			select {
			case <-ctx.Done():
				return nil, fmt.Errorf("netdisco: wait for login: %w", ctx.Err())
			case <-flight.done:
				continue
			}
		}
		if flight == nil {
			shared, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.timeout)
			flight = &loginFlight{
				generation: current, done: make(chan struct{}), cancel: cancel,
				waiters: make(map[<-chan struct{}]struct{}),
			}
			state.flight = flight
			go c.exchangeLogin(shared, flight)
		}
		flight.waiters[ctx.Done()] = struct{}{}
		state.mu.Unlock()
		return state.wait(ctx, flight)
	}
}

func (s *authState) wait(ctx context.Context, flight *loginFlight) (*authSession, error) {
	select {
	case <-ctx.Done():
	case <-flight.done:
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(flight.waiters, ctx.Done())
	if len(flight.waiters) == 0 && s.flight == flight {
		flight.cancel()
	}
	if err := ctx.Err(); err != nil {
		err = fmt.Errorf("netdisco: wait for login: %w", err)
		if flight.dispatched {
			err = unconfirmed(err)
		}
		return nil, err
	}
	return flight.session, flight.err
}

func (c *Client) exchangeLogin(ctx context.Context, flight *loginFlight) {
	defer flight.cancel()
	session, err := c.credentialExchange(ctx, flight)
	c.auth.mu.Lock()
	defer c.auth.mu.Unlock()
	if err == nil {
		switch {
		case ctx.Err() != nil:
			err = unconfirmed(ctx.Err())
		case c.auth.current != flight.generation || !flight.hasWaiter():
			err = unconfirmed(errors.New("netdisco: login superseded"))
		default:
			c.auth.current = session
			flight.session = session
		}
	}
	flight.err = err
	c.auth.flight = nil
	close(flight.done)
}

func (c *Client) credentialExchange(ctx context.Context, flight *loginFlight) (*authSession, error) {
	candidate, err := c.newSession()
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(c.loginOptions)
	if err != nil {
		return nil, &diagnosticError{operation: "encode login", cause: fmt.Errorf("%w: %w", ErrInvalidArgument, err)}
	}
	spec := requestSpec{method: http.MethodPost, path: "/login", body: data, login: flight}
	var grant tokenGrant
	if _, err := c.request(ctx, candidate, spec, &grant); err != nil {
		return nil, err
	}
	if err := validateAPIKey(grant.APIKey); err != nil {
		return nil, unconfirmed(invalidResponse("invalid login token"))
	}
	// The API can omit the username. A grant naming another account
	// must never publish its token or session cookies to this client.
	if grant.Username != "" && grant.Username != c.username {
		return nil, unconfirmed(ErrIdentityMismatch)
	}
	candidate.token = grant.token()
	return candidate, nil
}
