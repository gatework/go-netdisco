package netdisco_test

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/gatework/go-netdisco"
)

func loginAsync(ctx context.Context, c *netdisco.Client) <-chan error {
	done := make(chan error, 1)
	go func() { _, err := c.Auth.Login(ctx); done <- err }()
	return done
}

func TestLoginCancellationOwnership(t *testing.T) {
	for _, all := range []bool{false, true} {
		t.Run(map[bool]string{false: "initiator exits", true: "all callers exit"}[all], func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				release := make(chan struct{})
				var calls, canceled atomic.Int32
				c := transportClient(t, func(r *http.Request) (*http.Response, error) {
					calls.Add(1)
					select {
					case <-release:
						return fixtureResponse(200, `{"api_key":"good"}`), nil
					case <-r.Context().Done():
						canceled.Add(1)
						return nil, r.Context().Err()
					}
				}, netdisco.WithCredentials("user", "password"))
				first, stopFirst := context.WithCancel(t.Context())
				defer stopFirst()
				second, stopSecond := context.WithCancel(t.Context())
				defer stopSecond()
				a := loginAsync(first, c)
				synctest.Wait()
				b := loginAsync(second, c)
				synctest.Wait()
				stopFirst()
				if err := <-a; !errors.Is(err, context.Canceled) || !errors.Is(err, netdisco.ErrWriteUnconfirmed) {
					t.Fatalf("first caller: %v", err)
				}
				synctest.Wait()
				if canceled.Load() != 0 || calls.Load() != 1 {
					t.Fatal("canceled a shared exchange or started another")
				}
				if all {
					stopSecond()
					if err := <-b; !errors.Is(err, context.Canceled) {
						t.Fatalf("second caller: %v", err)
					}
					synctest.Wait()
					if canceled.Load() != 1 {
						t.Fatal("the last caller did not cancel the exchange")
					}
				} else {
					close(release)
					if err := <-b; err != nil {
						t.Fatal(err)
					}
				}
			})
		})
	}
}

func TestAbandonedLoginCannotPublish(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		var logins atomic.Int32
		c := transportClient(t, func(r *http.Request) (*http.Response, error) {
			if r.Header.Get("Cookie") != "" {
				t.Error("abandoned cookie leaked")
			}
			if r.URL.Path != "/login" {
				if r.Header.Get("Authorization") != "Bearer new" {
					t.Error("stale login published")
				}
				return fixtureResponse(200, "{}"), nil
			}
			if logins.Add(1) == 1 {
				<-r.Context().Done()
				<-release // A transport may deliver a response after cancellation.
				resp := fixtureResponse(200, `{"api_key":"old"}`)
				resp.Header.Add("Set-Cookie", "session=old; Path=/")
				return resp, nil
			}
			return fixtureResponse(200, `{"api_key":"new"}`), nil
		}, netdisco.WithCredentials("user", "password"))
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		first := loginAsync(ctx, c)
		synctest.Wait()
		cancel()
		if err := <-first; !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		second := loginAsync(t.Context(), c)
		synctest.Wait()
		if logins.Load() != 1 {
			t.Error("overlapping credential exchanges")
		}
		close(release)
		if err := <-second; err != nil {
			t.Fatal(err)
		}
		if _, err := c.Statistics(t.Context()); err != nil || logins.Load() != 2 {
			t.Fatalf("login state: %v, %d calls", err, logins.Load())
		}
	})
}

func TestLogoutSupersedesInFlightLogin(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		var logins atomic.Int32
		c := transportClient(t, func(r *http.Request) (*http.Response, error) {
			switch r.URL.Path {
			case "/login":
				if logins.Add(1) == 1 {
					<-release
					resp := fixtureResponse(200, `{"api_key":"stale"}`)
					resp.Header.Add("Set-Cookie", "session=stale; Path=/")
					return resp, nil
				}
				return fixtureResponse(200, `{"api_key":"fresh"}`), nil
			case "/logout":
				return fixtureResponse(200, "{}"), nil
			default:
				if r.Header.Get("Authorization") != "Bearer fresh" || r.Header.Get("Cookie") != "" {
					t.Error("stale login won over logout")
				}
				return fixtureResponse(200, "{}"), nil
			}
		}, netdisco.WithCredentials("user", "password"))
		login := loginAsync(t.Context(), c)
		synctest.Wait()
		if err := c.Auth.Logout(t.Context()); err != nil {
			t.Fatal(err)
		}
		// A caller arriving after logout must not inherit the old exchange's
		// dispatch marker, cookies or result, even while that exchange drains.
		ctx, cancel := context.WithCancel(t.Context())
		waiter := loginAsync(ctx, c)
		synctest.Wait()
		cancel()
		if err := <-waiter; !errors.Is(err, context.Canceled) || errors.Is(err, netdisco.ErrWriteUnconfirmed) {
			t.Errorf("canceled post-logout login: %v", err)
		}
		read := make(chan error, 1)
		go func() {
			_, err := c.Statistics(t.Context())
			read <- err
		}()
		synctest.Wait()
		if logins.Load() != 1 {
			t.Error("new login overlapped the previous generation")
		}
		close(release)
		if err := <-login; !errors.Is(err, netdisco.ErrWriteUnconfirmed) {
			t.Fatalf("late login: %v", err)
		}
		if err := <-read; err != nil {
			t.Fatalf("post-logout call joined stale login: %v", err)
		}
		if _, err := c.Statistics(t.Context()); err != nil || logins.Load() != 2 {
			t.Fatalf("login state: %v, %d calls", err, logins.Load())
		}
	})
}
