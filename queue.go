package netdisco

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

// Queue queries and changes Netdisco's backend job queue.
type Queue struct{ client *Client }

// JobSpec describes a submission, not a completed operation. Action is open to
// server plugins; an unknown action can be accepted but fail during processing.
type JobSpec struct {
	Action string `json:"action"`
	Device string `json:"device,omitzero"`
	Port   string `json:"port,omitzero"`
	Extra  string `json:"extra,omitzero"`
}

// JobFilter selects jobs for listing. Limit must be positive when set.
type JobFilter struct {
	Limit    *int
	Device   string
	Port     string
	Action   string
	Status   string
	Username string
	UserIP   string
	Backend  string
}

func (f JobFilter) values() (url.Values, error) {
	if f.Limit != nil && *f.Limit <= 0 {
		return nil, invalidArgument("job limit must be positive")
	}
	q := make(url.Values)
	setInt(q, "limit", f.Limit)
	for _, field := range []struct{ key, value string }{
		{"device", f.Device}, {"port", f.Port}, {"action", f.Action},
		{"status", f.Status}, {"username", f.Username}, {"userip", f.UserIP}, {"backend", f.Backend},
	} {
		// The upstream Perl truthiness check would silently drop this filter,
		// potentially broadening a deletion to the entire queue.
		if field.value == "0" {
			return nil, fmt.Errorf("%w: job filter %s cannot be represented by the server: 0", ErrInvalidArgument, field.key)
		}
		setString(q, field.key, field.value)
	}
	return q, nil
}

// Job preserves the queue row and server-formatted timestamps.
type Job struct {
	Job           int64   `json:"job"`
	Device        *string `json:"device"`
	DeviceKey     *string `json:"device_key"`
	Port          *string `json:"port"`
	Action        *string `json:"action"`
	Subaction     *string `json:"subaction"`
	Username      *string `json:"username"`
	UserIP        *string `json:"userip"`
	Status        *string `json:"status"`
	Backend       *string `json:"backend"`
	Log           *string `json:"log"`
	Entered       *string `json:"entered"`
	Started       *string `json:"started"`
	Finished      *string `json:"finished"`
	EnteredStamp  *string `json:"entered_stamp"`
	StartedStamp  *string `json:"started_stamp"`
	FinishedStamp *string `json:"finished_stamp"`
	Duration      *string `json:"duration"`
	Debug         *bool   `json:"debug"`
}

// QueueStatus has current counts and optionally time-scoped completion counts.
type QueueStatus struct {
	Queued  int64  `json:"queued"`
	Running int64  `json:"running"`
	Done    int64  `json:"done"`
	Failed  int64  `json:"failed"`
	Since   string `json:"since"`
}

// Status accepts the upstream duration grammar, e.g. "30m", "2h", "7d", or "".
func (q *Queue) Status(ctx context.Context, since string) (QueueStatus, error) {
	if since != "" {
		if len(since) < 2 || since[0] < '0' || since[0] > '9' || !strings.ContainsRune("mhd", rune(since[len(since)-1])) {
			return QueueStatus{}, invalidArgument("since must be an integer followed by m, h or d")
		}
		if _, err := strconv.ParseUint(since[:len(since)-1], 10, 64); err != nil {
			return QueueStatus{}, fmt.Errorf("%w: invalid since duration: %w", ErrInvalidArgument, err)
		}
	}
	values := make(url.Values)
	setString(values, "since", since)
	counts, err := get[struct {
		Queued  *int64 `json:"queued"`
		Running *int64 `json:"running"`
		Done    *int64 `json:"done"`
		Failed  *int64 `json:"failed"`
		Since   string `json:"since"`
	}](ctx, q.owner(), apiPath("queue", "status"), values)
	if err != nil {
		return QueueStatus{}, err
	}
	for _, n := range []*int64{counts.Queued, counts.Running, counts.Done, counts.Failed} {
		if n == nil || *n < 0 {
			return QueueStatus{}, invalidResponse("missing or negative queue count")
		}
	}
	if since == "" {
		since = "all time"
	}
	if counts.Since != since {
		return QueueStatus{}, invalidResponse("unexpected queue window")
	}
	return QueueStatus{Queued: *counts.Queued, Running: *counts.Running, Done: *counts.Done, Failed: *counts.Failed, Since: counts.Since}, nil
}

// Backends returns names reported by the backend skiplist.
func (q *Queue) Backends(ctx context.Context) ([]string, error) {
	return get[[]string](ctx, q.owner(), apiPath("queue", "backends"), nil)
}

// Jobs returns the server's newest-first bounded listing. There is no offset.
func (q *Queue) Jobs(ctx context.Context, filter JobFilter) ([]Job, error) {
	values, err := filter.values()
	if err != nil {
		return nil, err
	}
	rows, err := get[[]Job](ctx, q.owner(), apiPath("queue", "jobs"), values)
	if err != nil {
		return nil, err
	}
	if filter.Limit != nil && len(rows) > *filter.Limit {
		return nil, invalidResponse("job list exceeded requested limit")
	}
	seen := make(map[int64]struct{}, len(rows))
	for i := range rows {
		row := &rows[i]
		if _, exists := seen[row.Job]; exists || row.Job <= 0 || !filter.matches(row) {
			return nil, ErrIdentityMismatch
		}
		seen[row.Job] = struct{}{}
	}
	return rows, nil
}

// Submit submits a batch. Success proves the server accepted it, not that a
// worker completed it. Some custom-field actions execute inline. No IDs are
// returned. Ambiguous network/server errors are never retried automatically.
func (q *Queue) Submit(ctx context.Context, jobs []JobSpec) error {
	if len(jobs) == 0 {
		return invalidArgument("at least one job is required")
	}
	for i, job := range jobs {
		if strings.TrimSpace(job.Action) == "" {
			return fmt.Errorf("%w: job %d has no action", ErrInvalidArgument, i)
		}
	}
	result, err := send[struct {
		Error   *rejection `json:"error"`
		Success *bool      `json:"success"`
	}](
		ctx, q.owner(), http.MethodPost, apiPath("queue", "jobs"), nil, jobs,
	)
	if err != nil {
		return err
	}
	if result.Success == nil {
		return unconfirmed(invalidResponse("missing submission acknowledgement"))
	}
	if !*result.Success {
		return errors.New("netdisco: queue submission was not accepted")
	}
	return nil
}

func (q *Queue) owner() *Client {
	if q == nil {
		return nil
	}
	return q.client
}

func (f JobFilter) matches(row *Job) bool {
	return matchesJobAddress(f.Device, row.Device) && matchesJobAddress(f.UserIP, row.UserIP) &&
		matchesJobField(f.Action, row.Action) && matchesJobField(f.Port, row.Port) &&
		matchesJobField(f.Status, row.Status) && matchesJobField(f.Username, row.Username) &&
		matchesJobField(f.Backend, row.Backend)
}

func matchesJobField(want string, got *string) bool {
	return want == "" || got != nil && want == *got
}

func matchesJobAddress(want string, got *string) bool {
	if matchesJobField(want, got) {
		return true
	}
	addr, err := netip.ParseAddr(want)
	return err == nil && addr.Zone() == "" && got != nil && sameDevice(addr, *got)
}
