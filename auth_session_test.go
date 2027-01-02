package netdisco_test

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"

	"github.com/gatework/go-netdisco"
)

func fixtureResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func transportClient(t *testing.T, rt roundTripFunc, opts ...netdisco.Option) *netdisco.Client {
	t.Helper()
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Body != nil {
			defer req.Body.Close()
		}
		return rt(req)
	})
	return newClient(t, "https://example.test", append(opts, netdisco.WithHTTPClient(&http.Client{Transport: transport}))...)
}

func TestInvalidGrants(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, body string }{
		{"different user", `{"api_key":"private","username":"another","permanent":true}`},
		{"blank", `{"api_key":"  "}`},
		{"line break", `{"api_key":"private\r\n"}`},
		{"control", `{"api_key":"private\u0000suffix"}`},
		{"partial", `{"api_key":"private","permanent":"invalid"}`},
		{"trailing", `{"api_key":"private"} {}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var logins atomic.Int32
			c := transportClient(t, func(r *http.Request) (*http.Response, error) {
				if _, err := r.Cookie("session"); err == nil {
					t.Error("cookie from failed login escaped")
				}
				switch r.URL.Path {
				case "/login":
					if logins.Add(1) == 2 {
						return fixtureResponse(200, `{"api_key":"valid"}`), nil
					}
					resp := fixtureResponse(200, tc.body)
					resp.Header.Add("Set-Cookie", "session=obsolete; Path=/")
					return resp, nil
				case "/api/v1/user":
					return fixtureResponse(200, tc.body), nil
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
					return fixtureResponse(500, "{}"), nil
				}
			}, netdisco.WithCredentials("user", "password"))
			token, err := c.Auth.Login(t.Context())
			if err == nil || token != (netdisco.Token{}) || strings.Contains(err.Error(), "private") {
				t.Error("invalid login grant published or exposed")
			}
			token, err = c.Users.IssueToken(t.Context(), netdisco.TokenRequest{Username: "user"})
			if err == nil || token != (netdisco.Token{}) || strings.Contains(err.Error(), "private") {
				t.Error("invalid issued grant published or exposed")
			}
			if logins.Load() != 2 {
				t.Error("invalid token cached")
			}
		})
	}
}

func TestSessionRotation(t *testing.T) {
	t.Parallel()
	var login, logout atomic.Int32
	c := transportClient(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/login" {
			if r.Header.Get("Cookie") != "" {
				t.Error("previous cookies present on new login")
			}
			body, err := io.ReadAll(r.Body)
			if err != nil || string(body) != `{"permanent":true,"token_acl":"office"}` {
				t.Error("login options lost")
			}
			n := login.Add(1)
			resp := fixtureResponse(200, fmt.Sprintf(`{"api_key":"tok%d","permanent":false,"token_acl":"actual"}`, n))
			resp.Header.Add("Set-Cookie", fmt.Sprintf("session=s%d; Path=/", n))
			return resp, nil
		}
		if r.Header.Get("Cookie") != fmt.Sprintf("session=s%d", login.Load()) || r.Header.Get("Authorization") != fmt.Sprintf("Bearer tok%d", login.Load()) {
			t.Error("token and session do not match")
		}
		if r.URL.Path == "/logout" && logout.Add(1) == 1 {
			resp := fixtureResponse(200, `{"error":"failed"}`)
			resp.Header.Add("Set-Cookie", "session=failed; Path=/")
			return resp, nil
		}
		return fixtureResponse(200, "{}"), nil
	}, netdisco.WithCredentials("user", "password"), netdisco.WithLoginOptions(netdisco.LoginOptions{Permanent: true, TokenACL: "office"}))
	token, err := c.Auth.Login(t.Context())
	if err != nil || token.Permanent || token.TokenACL != "actual" {
		t.Fatal("server grant lost")
	}
	if err := c.Auth.Logout(t.Context()); err == nil {
		t.Error("accepted invalid logout response")
	}
	if err := c.Auth.Logout(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Statistics(t.Context()); err != nil || login.Load() != 2 {
		t.Error("no fresh login after logout")
	}
}

func TestCombinedRecoveryBudget(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ status, submits, logins int }{
		{200, 3, 2}, {404, 3, 2}, {401, 2, 2}, {403, 1, 1}, {500, 1, 1},
	} {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			t.Parallel()
			var logins, bootstraps, submits atomic.Int32
			c := transportClient(t, func(r *http.Request) (*http.Response, error) {
				switch r.Method + " " + r.URL.Path {
				case "POST /login":
					return fixtureResponse(200, fmt.Sprintf(`{"api_key":"key%d"}`, logins.Add(1))), nil
				case "GET /api/v1/statistics":
					bootstraps.Add(1)
					return fixtureResponse(tc.status, "{}"), nil
				case "POST /t/lab/api/v1/queue/jobs":
					submits.Add(1)
					data, err := io.ReadAll(r.Body)
					if err != nil || string(data) != `[{"action":"discover"}]` || r.Header.Get("Authorization") != fmt.Sprintf("Bearer key%d", logins.Load()) {
						t.Error("submission lost body or token")
					}
					return fixtureResponse(401, "{}"), nil
				default:
					t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
					return fixtureResponse(500, "{}"), nil
				}
			}, netdisco.WithCredentials("user", "password"), netdisco.WithTenantBodyWrites(), netdisco.WithTenant("lab"))
			err := c.Queue.Submit(t.Context(), []netdisco.JobSpec{{Action: "discover"}})
			status := 401
			if tc.status == 403 || tc.status == 500 {
				status = tc.status
			}
			failure, ok := errors.AsType[*netdisco.HTTPError](err)
			if !ok || errors.Is(err, netdisco.ErrWriteUnconfirmed) || failure.StatusCode != status || bootstraps.Load() != 1 || int(submits.Load()) != tc.submits || int(logins.Load()) != tc.logins {
				t.Fatalf("error=%v logins=%d submits=%d bootstrap=%d", err, logins.Load(), submits.Load(), bootstraps.Load())
			}
		})
	}
}

func TestFailedRenewalKeepsSession(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	c := transportClient(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/login" {
			if calls.Add(1) == 1 {
				resp := fixtureResponse(200, `{"api_key":"original"}`)
				resp.Header.Add("Set-Cookie", "session=original; Path=/")
				return resp, nil
			}
			resp := fixtureResponse(200, `{"api_key":"invalid","permanent":"wrong"}`)
			resp.Header.Add("Set-Cookie", "session=replaced; Path=/")
			return resp, nil
		}
		if r.Header.Get("Authorization") != "Bearer original" || r.Header.Get("Cookie") != "session=original" {
			t.Error("failed renewal displaced the session")
		}
		return fixtureResponse(200, "{}"), nil
	}, netdisco.WithCredentials("user", "password"))
	if _, err := c.Auth.Login(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Auth.Login(t.Context()); !errors.Is(err, netdisco.ErrWriteUnconfirmed) {
		t.Fatalf("invalid grant: %v", err)
	}
	if _, err := c.Statistics(t.Context()); err != nil || calls.Load() != 2 {
		t.Fatalf("session not retained: %v", err)
	}
}

func TestIncompleteTenantRecoveryDoesNotReplay(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name            string
		original, probe int
		body            string
	}{
		{"interrupted rejection", 401, 0, ""},
		{"interrupted probe", 401, 404, ""},
		{"null probe", 401, 200, "null"},
		{"malformed probe", 401, 200, "{"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var submits atomic.Int32
			c := transportClient(t, func(r *http.Request) (*http.Response, error) {
				if r.URL.Path == "/login" {
					return fixtureResponse(200, `{"api_key":"good"}`), nil
				}
				status := tc.probe
				if r.Method == http.MethodPost {
					submits.Add(1)
					status = tc.original
					if tc.probe != 0 {
						return fixtureResponse(401, "{}"), nil
					}
				}
				resp := fixtureResponse(status, tc.body)
				if tc.body == "" {
					resp.Body = io.NopCloser(failedReader{io.ErrUnexpectedEOF})
				}
				return resp, nil
			}, netdisco.WithCredentials("user", "pw"), netdisco.WithTenant("lab"), netdisco.WithTenantBodyWrites())
			err := c.Queue.Submit(t.Context(), []netdisco.JobSpec{{Action: "discover"}})
			if err == nil || errors.Is(err, netdisco.ErrWriteUnconfirmed) || submits.Load() != 1 {
				t.Fatalf("submits=%d error=%v", submits.Load(), err)
			}
			if tc.body == "" && !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatal("lost read failure")
			}
		})
	}
}

func TestRecoveryRequiresCompleteErrorBody(t *testing.T) {
	t.Parallel()
	for _, status := range []int{http.StatusUnauthorized, http.StatusNotFound} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()
			for _, tc := range []struct {
				name        string
				size        int
				interrupted bool
				wantErr     error
			}{
				{"at limit", 4096, false, nil},
				{"over limit", 4097, false, netdisco.ErrResponseTooLarge},
				{"interrupted at limit", 4096, true, io.ErrUnexpectedEOF},
				{"interrupted on overflow byte", 4097, true, netdisco.ErrResponseTooLarge},
			} {
				t.Run(tc.name, func(t *testing.T) {
					t.Parallel()
					var logins, submits, probes atomic.Int32
					opts := []netdisco.Option{netdisco.WithCredentials("user", "password")}
					if status == http.StatusNotFound {
						opts = append(opts, netdisco.WithTenant("lab"), netdisco.WithTenantBodyWrites())
					}
					body := &trackedBody{Reader: strings.NewReader(strings.Repeat(" ", tc.size-2) + "{}")}
					if tc.interrupted {
						body.Reader = iotest.DataErrReader(io.MultiReader(body.Reader, failedReader{io.ErrUnexpectedEOF}))
					}
					c := transportClient(t, func(r *http.Request) (*http.Response, error) {
						switch r.URL.Path {
						case "/login":
							logins.Add(1)
							return fixtureResponse(200, `{"api_key":"key"}`), nil
						case "/api/v1/statistics":
							probes.Add(1)
						case "/api/v1/queue/jobs", "/t/lab/api/v1/queue/jobs":
							if submits.Add(1) > 1 {
								return fixtureResponse(200, `{"success":true}`), nil
							}
							if status == http.StatusNotFound {
								return fixtureResponse(401, "{}"), nil
							}
						default:
							t.Errorf("unexpected route %s", r.URL.Path)
						}
						return &http.Response{StatusCode: status, Body: body}, nil
					}, opts...)
					err := c.Queue.Submit(t.Context(), []netdisco.JobSpec{{Action: "discover"}})
					if !body.closed.Load() {
						t.Error("error response left open")
					}
					if tc.interrupted && !errors.Is(err, io.ErrUnexpectedEOF) {
						t.Error("lost the read error returned with the last byte")
					}
					wantSubmits, wantLogins, wantProbes := int32(1), int32(1), int32(0)
					if status == http.StatusNotFound {
						wantProbes = 1
					}
					if tc.wantErr == nil {
						wantSubmits = 2
						if status == http.StatusUnauthorized {
							wantLogins = 2
						}
						if err != nil {
							t.Errorf("complete rejection prevented recovery: %v", err)
						}
					} else {
						failure, ok := errors.AsType[*netdisco.HTTPError](err)
						if !ok || failure.StatusCode != status || !errors.Is(err, tc.wantErr) ||
							errors.Is(err, netdisco.ErrWriteUnconfirmed) {
							t.Errorf("incomplete rejection lost status or cause: %v", err)
						}
					}
					if logins.Load() != wantLogins || submits.Load() != wantSubmits || probes.Load() != wantProbes {
						t.Errorf("logins=%d submits=%d probes=%d", logins.Load(), submits.Load(), probes.Load())
					}
				})
			}
		})
	}
}
