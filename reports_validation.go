package netdisco

import (
	"context"
	"net/url"
	"strings"
)

// Keep the public Run method schema-neutral. Named reports check the entire
// table before exposing any row, including rows beyond a consumer's display limit.
func (r *Reports) checked[T any](ctx context.Context, report reportID, query url.Values, valid func(*T) bool) ([]T, error) {
	rows, err := r.Run[T](ctx, report.ref(), query)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if !valid(&rows[i]) {
			return nil, ErrIdentityMismatch
		}
	}
	return rows, nil
}

// A named report can require a numeric column even when zero is valid.
// Decode its nullable wire representation separately from the public row.
func (r *Reports) project[W, T any](ctx context.Context, report reportID, query url.Values, project func(W) (T, error)) ([]T, error) {
	rows, err := r.Run[W](ctx, report.ref(), query)
	if err != nil {
		return nil, err
	}
	out := make([]T, len(rows))
	for i, row := range rows {
		out[i], err = project(row)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func reportPort(ip, port string) bool {
	return validDeviceIP(ip) && strings.TrimSpace(port) != ""
}

func reportCounts(values ...*int64) bool {
	for _, v := range values {
		if v == nil || *v < 0 {
			return false
		}
	}
	return true
}

// The web hook drops a scalar "false" before the report runs.
func reportTerm(value string) bool {
	return strings.TrimSpace(value) != "" && value != "false"
}

// vlanCount stores n+1, reserving zero for absent or null. A nonnegative
// int64 always has room for this offset in uint64. Keeping presence inline
// avoids one heap allocation per row in large port and device reports.
type vlanCount uint64

func (c *vlanCount) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*c = 0
		return nil
	}
	var n int64
	if err := decodeInteger(data, &n); err != nil {
		return err
	}
	if n < 0 {
		return invalidResponse("negative VLAN count")
	}
	*c = vlanCount(n) + 1
	return nil
}

func (c vlanCount) value() int64 { return int64(c - 1) }
