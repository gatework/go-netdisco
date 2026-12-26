package netdisco

import (
	"bytes"
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// requestSpec contains only replayable data. Every attempt builds its own
// request and reader, including after a transport has consumed the body.
type requestSpec struct {
	method        string
	path          string
	query         url.Values
	body          []byte
	login         *loginFlight
	defaultTenant bool
	allowNull     bool
}

func get[T any](ctx context.Context, c *Client, path string, query url.Values) (T, error) {
	return execute[T](ctx, c, requestSpec{method: http.MethodGet, path: path, query: query}, nil)
}

func send[T any](ctx context.Context, c *Client, method, path string, query url.Values, body any) (T, error) {
	return execute[T](ctx, c, requestSpec{method: method, path: path, query: query}, body)
}

func execute[T any](ctx context.Context, c *Client, spec requestSpec, body any) (T, error) {
	var zero T
	if c == nil || c.base == nil {
		return zero, errNoClient
	}
	if ctx == nil {
		return zero, invalidArgument("nil context")
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return zero, fmt.Errorf("netdisco: request canceled: %w", err)
	}
	if body != nil && c.tenant != "" && !c.tenantBodyWrites {
		return zero, ErrTenantBodyWriteDisabled
	}
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return zero, &requestError{operation: "encode request body", cause: fmt.Errorf("%w: %w", ErrInvalidArgument, err)}
		}
		spec.body = data
	}
	var result *T
	if err := c.dataRequest(ctx, spec, &result); err != nil {
		return zero, err
	}
	// Decoding buffered data (including custom report rows) can outlast
	// the deadline. A confirmed write still needs its acknowledgement.
	if err := ctx.Err(); err != nil && !spec.mutates() {
		return zero, fmt.Errorf("netdisco: read canceled: %w", err)
	}
	if result == nil {
		if spec.allowNull {
			return zero, nil
		}
		return zero, spec.failure(invalidResponse("unexpected null response"))
	}
	return *result, nil
}

// There is one budget for the complete operation. The default-tenant probe
// can establish the outer tenant session even when no statistics exist.
// No data write is redirected to the default tenant.
func (c *Client) dataRequest(ctx context.Context, spec requestSpec, out any) error {
	session := c.authentication()
	if session.token.APIKey == "" && c.username != "" {
		var err error
		session, err = c.login(ctx, session, false)
		if err != nil {
			return dataLoginError(err)
		}
	}
	status, err := c.request(ctx, session, spec, out)
	if status == http.StatusUnauthorized && c.tenant != "" && session.token.APIKey != "" {
		probe := requestSpec{method: http.MethodGet, path: apiPath("statistics"), defaultTenant: true}
		var stats *struct{}
		status, err = c.request(ctx, session, probe, &stats)
		if err == nil && stats == nil {
			return invalidResponse("null statistics during tenant bootstrap")
		}
		if err == nil || (status == http.StatusNotFound) {
			status, err = c.request(ctx, session, spec, out)
		}
	}
	if status != http.StatusUnauthorized || c.username == "" {
		return err
	}
	session, err = c.login(ctx, session, true)
	if err != nil {
		return dataLoginError(err)
	}
	_, err = c.request(ctx, session, spec, out)
	return err
}

// Logout changes remote state even though Netdisco exposes it as a GET.
func (spec requestSpec) mutates() bool {
	return spec.method != http.MethodGet || spec.path == "/logout"
}

// Only call failure after handing the operation to the HTTP client.
func (spec requestSpec) failure(err error) error {
	if spec.mutates() {
		return unconfirmed(err)
	}
	return err
}

// Status belongs exclusively to the current response. A nested HTTPError
// from a transport or decoder cannot authorize replaying a write.
func (c *Client) request(ctx context.Context, session *authSession, spec requestSpec, out any) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, fmt.Errorf("netdisco: request canceled: %w", err)
	}
	tenant := c.tenant
	if spec.defaultTenant {
		tenant = ""
	}
	endpoint, err := c.endpointFor(spec.path, spec.query, tenant)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, spec.method, endpoint.String(), bytes.NewReader(spec.body))
	if err != nil {
		return 0, &requestError{operation: "build request", cause: err}
	}
	req.Header.Set("Accept", "application/json")
	if spec.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	switch {
	case spec.login != nil:
		req.SetBasicAuth(c.username, c.password)
	case session.token.APIKey != "":
		req.Header.Set("Authorization", "Bearer "+session.token.APIKey)
	}
	if err := ctx.Err(); err != nil {
		return 0, fmt.Errorf("netdisco: request canceled: %w", err)
	}
	if spec.login != nil && !c.auth.beginLogin(spec.login) {
		return 0, errors.New("netdisco: login superseded before dispatch")
	}
	resp, err := session.http.Do(req)
	if err != nil {
		return 0, spec.failure(&requestError{operation: spec.method + " " + spec.path, cause: err})
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		err = responseError(resp, spec.method, spec.path)
		// Preserve the HTTP status in the error, but a failed body read
		// is not a clean rejection and must never trigger replay.
		if errors.Unwrap(err) != nil && (resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusNotFound) {
			return 0, err
		}
		if resp.StatusCode < 400 || resp.StatusCode >= 500 || resp.StatusCode == http.StatusRequestTimeout {
			err = spec.failure(err)
		}
		return resp.StatusCode, err
	}
	limited := &responseReader{reader: resp.Body, remaining: c.responseLimit}
	err = json.UnmarshalRead(limited, out, wireOptions)
	if limited.readErr != nil {
		err = limited.readErr
	} else if err != nil {
		err = fmt.Errorf("%w: %w", ErrInvalidResponse, err)
	}
	if err != nil {
		return resp.StatusCode, spec.failure(&requestError{operation: "decode " + spec.method + " " + spec.path, cause: err})
	}
	return resp.StatusCode, nil
}
