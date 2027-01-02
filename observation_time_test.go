package netdisco_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gatework/go-netdisco"
)

func TestParseObservationTime(t *testing.T) {
	t.Parallel()
	la, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatal(err)
	}
	lordHowe, err := time.LoadLocation("Australia/Lord_Howe")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		text    *string
		zone    *time.Location
		want    string
		invalid bool
	}{
		{"missing", nil, la, "", false},
		{"empty", new(""), nil, "", false},
		{"no zone", new("2026-01-01 10:05:04.042"), nil, "", false},
		{"installed zone", new("2026-01-01 10:05:04.042"), la, "2026-01-01T18:05:04.042Z", false},
		{"future", new("2099-01-01T01:02:03.123456789Z"), la, "2099-01-01T01:02:03.123456789Z", false},
		{"short offset", new("2026-01-01 10:05:04+08"), nil, "2026-01-01T02:05:04Z", false},
		{"numeric offset", new("2026-01-01 10:05:04.042-0330"), nil, "2026-01-01T13:35:04.042Z", false},
		{"fractional offset", new("2026-01-01 10:05:04+05:45"), la, "2026-01-01T04:20:04Z", false},
		{"gap", new("2026-03-08 02:30:00"), la, "", true},
		{"fold", new("2026-11-01 01:30:00"), la, "", true},
		{"explicit fold", new("2026-11-01 01:30:00-07:00"), la, "2026-11-01T08:30:00Z", false},
		{"unambiguous after fold", new("2026-11-01 02:00:00"), la, "2026-11-01T10:00:00Z", false},
		{"half hour fold", new("2026-04-05 01:45:00"), lordHowe, "", true},
		{"half hour gap", new("2026-10-04 02:10:00"), lordHowe, "", true},
		{"invalid date without zone", new("2026-02-29 12:00:00"), nil, "", true},
		{"invalid offset hours and minutes", new("2026-01-01T10:05:04+24:60"), nil, "", true},
		{"invalid offset hours", new("2026-01-01T10:05:04+24"), nil, "", true},
		{"truncation", new("2026-01-01T10:05:04.1234567891+00:00"), nil, "", true},
		{"invalid offset", new("2026-01-01 10:05:04-24:00"), nil, "", true},
		{"invalid minutes", new("2026-01-01 10:05:04+0860"), nil, "", true},
		{"private value", new("private"), nil, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok, err := netdisco.ParseObservationTime(tc.text, tc.zone)
			if errors.Is(err, netdisco.ErrInvalidArgument) != tc.invalid || (err != nil) != tc.invalid ||
				err != nil && strings.Contains(err.Error(), "private") || ok != (tc.want != "") ||
				!ok && !got.IsZero() || ok && (got.Location() != time.UTC || got.Format(time.RFC3339Nano) != tc.want) {
				t.Fatalf("got %v ok=%t error=%v", got, ok, err)
			}
		})
	}
}

func FuzzParseObservationTime(f *testing.F) {
	for _, value := range []string{"2026-01-02 03:04:05+08", "2026-01-02T03:04:05.987654321Z", "2026-01-02 03:04:05", ""} {
		f.Add(value)
	}
	f.Fuzz(func(t *testing.T, value string) {
		stamp, ok, err := netdisco.ParseObservationTime(&value, time.UTC)
		if !ok {
			if !stamp.IsZero() {
				t.Fatal("partial timestamp")
			}
			return
		}
		if err != nil || stamp.Location() != time.UTC {
			t.Fatal("expected a UTC instant")
		}
		// A valid input on a year boundary may fall outside the four-digit
		// RFC3339 year range after normalizing the offset to UTC.
		if stamp.Year() < 0 || stamp.Year() > 9999 {
			return
		}
		again, known, roundErr := netdisco.ParseObservationTime(new(stamp.Format(time.RFC3339Nano)), nil)
		if roundErr != nil || !known || !again.Equal(stamp) {
			t.Fatal("timestamp changed after roundtrip")
		}
	})
}
