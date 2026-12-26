package netdisco

import "log/slog"

// String hides credentials and session state in formatted output.
func (*Client) String() string { return "netdisco.Client{redacted}" }

// GoString keeps credentials out of %#v output.
func (c *Client) GoString() string { return c.String() }

// LogValue hides client configuration from structured logs.
func (c *Client) LogValue() slog.Value { return slog.StringValue(c.String()) }

// String hides the key and grant details in formatted output.
func (Token) String() string { return "netdisco.Token{redacted}" }

// GoString keeps token details out of %#v output.
func (t Token) GoString() string { return t.String() }

// LogValue hides token details from structured logs. Explicit JSON encoding
// still includes the key.
func (t Token) LogValue() slog.Value { return slog.StringValue(t.String()) }

// String omits the server message even when formatting an HTTPError by value.
func (e HTTPError) String() string { return e.Error() }

// GoString omits the server message and underlying cause from %#v output.
func (e HTTPError) GoString() string { return e.Error() }

// LogValue preserves the HTTP diagnostic without logging server content.
func (e HTTPError) LogValue() slog.Value { return slog.StringValue(e.Error()) }
