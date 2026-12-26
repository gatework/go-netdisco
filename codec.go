package netdisco

import (
	"bytes"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
)

// JSONFields preserves custom-field values without float64 rounding. Netdisco
// may encode JSONB directly or as a JSON string. Nil preserves absent/null.
type JSONFields map[string]json.RawMessage

// UnmarshalJSON preserves nullable raw values and decodes string-encoded objects.
func (f *JSONFields) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if bytes.Equal(data, []byte("null")) {
		*f = nil
		return nil
	}
	if len(data) > 0 && data[0] == '"' {
		var value string
		if err := jsonv2.Unmarshal(data, &value); err != nil {
			return err
		}
		data = []byte(value)
	}
	var fields map[string]json.RawMessage
	if err := jsonv2.Unmarshal(data, &fields); err != nil {
		return fmt.Errorf("decode custom fields: %w", err)
	}
	if fields == nil {
		return errors.New("netdisco: encoded custom fields must be an object")
	}
	*f = fields
	return nil
}

// Only fields declared as logical scalars receive compatibility conversion.
// Text VLANs, timestamps and speed labels retain their upstream representation.
var wireOptions = jsonv2.WithUnmarshalers(jsonv2.JoinUnmarshalers(
	jsonv2.UnmarshalFunc(func(data []byte, out *bool) error {
		if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
			*out = false
			return nil
		}
		text, err := scalarText(data)
		if err != nil {
			return err
		}
		switch text {
		case "true", "1":
			*out = true
		case "false", "0":
			*out = false
		default:
			return fmt.Errorf("invalid boolean %q", text)
		}
		return nil
	}),
	jsonv2.UnmarshalFunc(func(data []byte, out *float64) error {
		if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
			*out = 0
			return nil
		}
		text, err := scalarText(data)
		if err != nil {
			return err
		}
		value, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return fmt.Errorf("invalid number: %w", err)
		}
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return errors.New("non-finite number")
		}
		*out = value
		return nil
	}),
	jsonv2.UnmarshalFunc(func(data []byte, out *int64) error { return decodeInteger(data, out) }),
	jsonv2.UnmarshalFunc(func(data []byte, out *int) error { return decodeInteger(data, out) }),
))

func scalarText(data []byte) (string, error) {
	data = bytes.TrimSpace(data)
	if len(data) > 0 && data[0] == '"' {
		var text string
		if err := jsonv2.Unmarshal(data, &text); err != nil {
			return "", err
		}
		return text, nil
	}
	return string(data), nil
}

func decodeInteger[T ~int | ~int64](data []byte, out *T) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		*out = 0
		return nil
	}
	text, err := scalarText(data)
	if err != nil {
		return err
	}
	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid integer: %w", err)
	}
	if int64(T(value)) != value {
		return errors.New("integer overflow")
	}
	*out = T(value)
	return nil
}

func decodeJSON(data []byte, out any) error { return jsonv2.Unmarshal(data, out, wireOptions) }

// A non-null error field contradicts a successful write acknowledgement.
// Fail decoding without carrying server text into the default error message.
type rejection struct{}

func (*rejection) UnmarshalJSON([]byte) error {
	return errors.New("netdisco: error in write acknowledgement")
}

type tokenGrant struct {
	APIKey    string     `json:"api_key"`
	Username  string     `json:"username"`
	Permanent *bool      `json:"permanent"`
	TokenACL  string     `json:"token_acl"`
	Error     *rejection `json:"error"`
}

func (g tokenGrant) token() Token {
	return Token{APIKey: g.APIKey, Username: g.Username, Permanent: g.Permanent != nil && *g.Permanent, TokenACL: g.TokenACL}
}

// deletionResult distinguishes a confirmed zero count from a missing acknowledgment.
type deletionResult struct {
	Deleted *int64     `json:"deleted"`
	Error   *rejection `json:"error"`
}

func (r deletionResult) count(err error) (int64, error) {
	if err != nil {
		return 0, err
	}
	if r.Deleted == nil || *r.Deleted < 0 {
		return 0, unconfirmed(invalidResponse("missing or invalid deletion count"))
	}
	return *r.Deleted, nil
}

type responseReader struct {
	// PeekKind in a custom decoder can replace a read failure with a
	// shape error. Retain the original failure across subsequent reads.
	readErr   error
	reader    io.Reader
	remaining int64
}

func (r *responseReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if r.readErr != nil {
		return 0, r.readErr
	}
	if r.remaining == 0 {
		var b [1]byte
		n, err := r.reader.Read(b[:])
		if n > 0 {
			r.readErr = ErrResponseTooLarge
			if err != nil && !errors.Is(err, io.EOF) {
				r.readErr = errors.Join(r.readErr, err)
			}
			return 0, r.readErr
		}
		if err != nil && err != io.EOF {
			r.readErr = err
		}
		return 0, err
	}
	if int64(len(p)) > r.remaining {
		p = p[:r.remaining]
	}
	n, err := r.reader.Read(p)
	r.remaining -= int64(n)
	if err != nil && err != io.EOF {
		r.readErr = err
	}
	return n, err
}

// emptyAck is the pinned logout/import response. An unrelated object (e.g.
// a proxy's JSON error with HTTP 200) must not confirm a write.
type emptyAck struct{}

func (*emptyAck) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := jsonv2.Unmarshal(data, &fields); err != nil {
		return err
	}
	if fields == nil || len(fields) != 0 {
		return errors.New("netdisco: expected an empty acknowledgement object")
	}
	return nil
}
