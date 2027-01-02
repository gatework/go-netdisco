package netdisco

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// ErrResponseTooLarge indicates that a successful response exceeded
// WithResponseLimit or an HTTP error body exceeded the fixed 4 KiB limit.
var ErrResponseTooLarge = errors.New("netdisco: response exceeds size limit")

// RequestPhase identifies which exchange failed. Authentication and tenant
// bootstrap retain their phase even if their own responses were malformed.
type RequestPhase string

// Request phases for errors and diagnostic events.
const (
	PhaseUnknown         RequestPhase = ""
	PhaseBusiness        RequestPhase = "business"
	PhaseAuthentication  RequestPhase = "authentication"
	PhaseTenantBootstrap RequestPhase = "tenant_bootstrap"
	PhaseDecode          RequestPhase = "decode"
)

// String returns the stable diagnostic name.
func (p RequestPhase) String() string { return string(p) }

// Valid reports whether the phase identifies a known exchange.
func (p RequestPhase) Valid() bool {
	return p == PhaseBusiness || p == PhaseAuthentication || p == PhaseTenantBootstrap || p == PhaseDecode
}

// RequestError describes a failed HTTP exchange. Use errors.As to inspect its
// cause, including an HTTPError. Use IsNotFound before inferring absence.
type RequestError struct {
	Phase    RequestPhase
	cause    error
	notFound bool
}

func (e *RequestError) Error() string {
	if e.cause == nil {
		return "netdisco: request failed"
	}
	return e.cause.Error()
}

func (e *RequestError) Unwrap() error { return e.cause }

// NotFound reports whether this exchange established resource absence.
func (e *RequestError) NotFound() bool { return e != nil && e.notFound }

func (e *RequestError) resourceAbsent() bool { return e.NotFound() }

// IsNotFound reports a complete 404 response to the requested business GET.
// For composite port reads, only a port GET establishes port absence.
// A device-wide batch failure takes precedence over earlier port errors.
// A nested transport status, login failure or incomplete body cannot establish
// absence. Wrapping the returned error with %w preserves its provenance.
func IsNotFound(err error) bool {
	e, ok := errors.AsType[interface {
		error
		resourceAbsent() bool
	}](err)
	return ok && e.resourceAbsent()
}

// Transport and decoder errors can include full URLs or data. Preserve the
// cause for errors.Is and errors.As without including it in routine output.
type diagnosticError struct {
	operation string
	cause     error
}

func (e *diagnosticError) Error() string { return "netdisco: " + e.operation + " failed" }
func (e *diagnosticError) Unwrap() error { return e.cause }

// HTTPError carries an unsuccessful status and bounded server message.
// Path excludes query values. Transport/body-read causes remain inspectable.
// Message can contain echoed query values and is omitted from Error.
//
//nolint:recvcheck // Redact both values and pointers without making HTTPError values implement error.
type HTTPError struct {
	Method     string
	Path       string
	StatusCode int
	Message    string
	cause      error
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("netdisco: %s %s: http %d", e.Method, e.Path, e.StatusCode)
}
func (e *HTTPError) Unwrap() error { return e.cause }

func responseError(resp *http.Response, method, path string) error {
	const messageLimit = 4096
	// Authentication recovery requires a complete rejection. A bounded
	// prefix alone cannot establish that the error body reached EOF.
	data, err := io.ReadAll(&responseReader{reader: resp.Body, remaining: messageLimit})
	failure := &HTTPError{Method: method, Path: path, StatusCode: resp.StatusCode, cause: err}
	var payload struct {
		Error string `json:"error"`
	}
	if decodeErr := decodeJSON(data, &payload); decodeErr == nil {
		failure.Message = strings.TrimSpace(payload.Error)
	}
	// Do not expose arbitrary HTML or a proxy's echoed request.
	if failure.Message == "" {
		failure.Message = strings.ToLower(http.StatusText(resp.StatusCode))
	}
	return failure
}

// ErrTenantBodyWriteDisabled indicates that no request was sent because
// tenant forwarding may discard the request body. See WithTenantBodyWrites.
var ErrTenantBodyWriteDisabled = errors.New("netdisco: tenant request body writes disabled")

// ErrWriteUnconfirmed marks a dispatched operation whose effect is unknown.
// Inspect the underlying cause with errors.Is or errors.As and reconcile
// remote state before considering another submission.
var ErrWriteUnconfirmed = errors.New("netdisco: write outcome unconfirmed")

type unconfirmedWriteError struct{ cause error }

func (e *unconfirmedWriteError) Error() string {
	return ErrWriteUnconfirmed.Error() + ": " + e.cause.Error()
}
func (e *unconfirmedWriteError) Unwrap() error        { return e.cause }
func (e *unconfirmedWriteError) Is(target error) bool { return target == ErrWriteUnconfirmed }

func unconfirmed(err error) error { return &unconfirmedWriteError{cause: err} }

// A failed credential exchange can be ambiguous for an explicit Login. It
// cannot make the caller's still unsent (or rejected) data operation ambiguous.
func dataLoginError(err error) error {
	if failure, ok := errors.AsType[*unconfirmedWriteError](err); ok {
		err = failure.cause
	}
	if errors.Is(err, ErrWriteUnconfirmed) {
		err = &implicitLoginError{cause: err}
	}
	return authFailure(err)
}

func authFailure(err error) error {
	if e, ok := err.(*RequestError); ok && e.Phase == PhaseAuthentication { //nolint:errorlint // A nested request must never determine the outer phase.
		return e
	}
	return &RequestError{Phase: PhaseAuthentication, cause: err}
}

// An injected transport may perform a separate write of its own. Forward
// diagnostic lookups without letting its write marker cross the login boundary.
// Unwrap would let errors.Is walk past the boundary.
type implicitLoginError struct{ cause error }

func (e *implicitLoginError) Error() string { return e.cause.Error() }
func (e *implicitLoginError) Is(target error) bool {
	return target != ErrWriteUnconfirmed && errors.Is(e.cause, target)
}
func (e *implicitLoginError) As(target any) bool { return errors.As(e.cause, target) }

var errNoClient = invalidArgument("use New to construct a client")
