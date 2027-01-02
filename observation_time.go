package netdisco

import (
	"cmp"
	"regexp"
	"strings"
	"time"
)

// time.Parse also accepts offset hours of 24 and minutes of 60, and silently
// truncates extra fractional digits. Reject those before resolving an instant.
var observationTimestamp = regexp.MustCompile(`^([0-9]{4}-[0-9]{2}-[0-9]{2}[ T][0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]{1,9})?)(Z|[+-](?:[01][0-9]|2[0-3])(?::?[0-5][0-9])?)?$`)

// ParseObservationTime returns an RFC3339Nano or PostgreSQL timestamp in UTC.
// An explicit offset takes priority over zone. Missing or empty timestamps and
// valid local timestamps without a supplied zone return a zero time, false
// and nil. Malformed, nonexistent or ambiguous local times return an error
// matching ErrInvalidArgument. The caller chooses any freshness threshold.
func ParseObservationTime(raw *string, zone *time.Location) (time.Time, bool, error) {
	if raw == nil || *raw == "" {
		return time.Time{}, false, nil
	}
	parts := observationTimestamp.FindStringSubmatch(*raw)
	if parts == nil {
		return time.Time{}, false, invalidArgument("invalid observation timestamp")
	}
	text := strings.Replace(parts[1], "T", " ", 1)
	if offset := parts[2]; offset != "" {
		switch len(offset) {
		case 3:
			offset += ":00"
		case 5:
			offset = offset[:3] + ":" + offset[3:]
		}
		stamp, err := time.ParseInLocation(time.DateTime+"Z07:00", text+offset, time.UTC)
		if err != nil {
			return time.Time{}, false, invalidArgument("invalid observation timestamp")
		}
		return stamp.UTC(), true, nil
	}
	// Validate the calendar even if the installation zone is unknown.
	stamp, err := time.ParseInLocation(time.DateTime, text, cmp.Or(zone, time.UTC))
	if err != nil || stamp.Format(time.DateTime) != text[:len(time.DateTime)] {
		return time.Time{}, false, invalidArgument("invalid or nonexistent local observation time")
	}
	if zone == nil {
		return time.Time{}, false, nil
	}
	if repeatedWallTime(stamp) {
		return time.Time{}, false, invalidArgument("ambiguous local observation time")
	}
	return stamp.UTC(), true, nil
}

// Check both adjacent periods because time.ParseInLocation can choose
// either occurrence of a repeated wall time. Transitions can be non-hourly.
func repeatedWallTime(stamp time.Time) bool {
	start, end := stamp.ZoneBounds()
	_, offset := stamp.Zone()
	for _, boundary := range []time.Time{start, end} {
		if boundary.IsZero() {
			continue
		}
		if boundary.Equal(start) {
			boundary = boundary.Add(-time.Nanosecond)
		}
		_, other := boundary.Zone()
		if offset != other {
			candidate := stamp.Add(time.Duration(offset-other) * time.Second)
			if _, actual := candidate.Zone(); actual == other {
				return true
			}
		}
	}
	return false
}
