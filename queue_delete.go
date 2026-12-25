package netdisco

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"net/url"
)

// JobDeleteOptions selects jobs and skiplist records in the selected tenant.
// Only Device, Action and Backend restrict the skiplist. An Action matches
// an entire record containing that action, even if it includes other actions.
// Set AllowBroaderSkiplist to acknowledge job-only filters. With only those
// filters every skiplist record in the tenant will be cleared.
type JobDeleteOptions struct {
	Device               string
	Action               string
	Backend              string
	Port                 string
	Status               string
	Username             string
	UserIP               string
	AllowBroaderSkiplist bool
}

// DeviceJobDeleteOptions narrows deletion within one device. Only Action
// and Backend further restrict its skiplist. AllowBroaderSkiplist acknowledges
// that Port, Status, Username and UserIP restrict jobs alone.
type DeviceJobDeleteOptions struct {
	Action               string
	Backend              string
	Port                 string
	Status               string
	Username             string
	UserIP               string
	AllowBroaderSkiplist bool
}

// Delete removes matching jobs and skiplist entries. The count includes jobs
// only. An empty selection is invalid. Use Clear for an intentional full purge.
func (q *Queue) Delete(ctx context.Context, opts JobDeleteOptions) (int64, error) {
	return deleteSelected(ctx, q.owner(), apiPath("queue", "jobs"), opts)
}

// Clear removes ALL jobs and skiplist entries in the selected tenant.
// The returned count includes jobs only.
func (q *Queue) Clear(ctx context.Context) (int64, error) {
	return deleteJobs(ctx, q.owner(), apiPath("queue", "jobs"), nil)
}

// DeleteJobs removes selected jobs and skiplist entries for a device.
// The count includes jobs only. Use ClearJobs for the whole device.
func (s *Devices) DeleteJobs(ctx context.Context, ip netip.Addr, opts DeviceJobDeleteOptions) (int64, error) {
	if err := validateDevice(ip); err != nil {
		return 0, err
	}
	return deleteSelected(ctx, s.owner(), apiPath("object", "device", ip.String(), "jobs"), JobDeleteOptions{
		Port: opts.Port, Action: opts.Action, Status: opts.Status, Username: opts.Username,
		UserIP: opts.UserIP, Backend: opts.Backend, AllowBroaderSkiplist: opts.AllowBroaderSkiplist,
	})
}

// ClearJobs removes ALL jobs and skiplist entries for one device.
// The returned count includes jobs only.
func (s *Devices) ClearJobs(ctx context.Context, ip netip.Addr) (int64, error) {
	if err := validateDevice(ip); err != nil {
		return 0, err
	}
	return deleteJobs(ctx, s.owner(), apiPath("object", "device", ip.String(), "jobs"), nil)
}

func deleteSelected(ctx context.Context, c *Client, path string, opts JobDeleteOptions) (int64, error) {
	filter := JobFilter{Device: opts.Device, Action: opts.Action, Backend: opts.Backend,
		Port: opts.Port, Status: opts.Status, Username: opts.Username, UserIP: opts.UserIP}
	query, err := filter.values()
	if err != nil {
		return 0, err
	}
	if len(query) == 0 {
		return 0, errors.New("netdisco: empty deletion filter, use Clear or ClearJobs")
	}
	jobOnly := opts.Port != "" || opts.Status != "" || opts.Username != "" || opts.UserIP != ""
	if jobOnly && !opts.AllowBroaderSkiplist {
		return 0, errors.New("netdisco: job-only filters require AllowBroaderSkiplist")
	}
	return deleteJobs(ctx, c, path, query)
}

func deleteJobs(ctx context.Context, c *Client, path string, query url.Values) (int64, error) {
	result, err := send[deletionResult](ctx, c, http.MethodDelete, path, query, nil)
	return result.count(err)
}
