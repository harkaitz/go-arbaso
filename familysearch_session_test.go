package arbaso

// Unit tests for the FSSession concurrency/throttle overrides added so
// "familysearch:concurrency=N,minrequestms=N" (see cmd/arbaso/familysearch.go)
// has something real to configure. These are pure in-memory struct tests:
// no FamilySearch login/network call is made (the actual HTTP behaviour
// of GetURL/GetPortrait/login is deliberately NOT exercised here).

import (
	"testing"
	"time"
)

func TestFSSessionConcurrencyDefault(t *testing.T) {
	s := &FSSession{}
	if got := s.concurrencyVal(); got != fsFetchConcurrency {
		t.Fatalf("concurrencyVal() with no override = %d, want default %d", got, fsFetchConcurrency)
	}
}

func TestFSSessionConcurrencyOverride(t *testing.T) {
	s := &FSSession{}
	s.SetConcurrency(2)
	if got := s.concurrencyVal(); got != 2 {
		t.Fatalf("concurrencyVal() after SetConcurrency(2) = %d, want 2", got)
	}
}

func TestFSSessionConcurrencyIgnoresNonPositive(t *testing.T) {
	s := &FSSession{}
	s.SetConcurrency(2)
	s.SetConcurrency(0)
	s.SetConcurrency(-5)
	if got := s.concurrencyVal(); got != 2 {
		t.Fatalf("concurrencyVal() after SetConcurrency(0)/(-5) = %d, want unchanged 2", got)
	}
}

func TestFSSessionMinRequestIntervalDefault(t *testing.T) {
	s := &FSSession{}
	if got := s.minRequestIntervalVal(); got != fsMinRequestInterval {
		t.Fatalf("minRequestIntervalVal() with no override = %v, want default %v", got, fsMinRequestInterval)
	}
}

func TestFSSessionMinRequestIntervalOverride(t *testing.T) {
	s := &FSSession{}
	s.SetMinRequestInterval(10 * time.Millisecond)
	if got := s.minRequestIntervalVal(); got != 10*time.Millisecond {
		t.Fatalf("minRequestIntervalVal() after override = %v, want 10ms", got)
	}
}

func TestFSSessionMinRequestIntervalIgnoresNonPositive(t *testing.T) {
	s := &FSSession{}
	s.SetMinRequestInterval(10 * time.Millisecond)
	s.SetMinRequestInterval(0)
	s.SetMinRequestInterval(-time.Second)
	if got := s.minRequestIntervalVal(); got != 10*time.Millisecond {
		t.Fatalf("minRequestIntervalVal() after override(0)/(negative) = %v, want unchanged 10ms", got)
	}
}

// TestFSSessionTokenConcurrentAccess exercises the tokenMu-guarded
// token()/setToken() accessors (added alongside reLogin to fix the 401
// re-login race that caused "familysearch" to hang under concurrent bulk
// downloads) under -race, without any real login/network call.
func TestFSSessionTokenConcurrentAccess(t *testing.T) {
	s := &FSSession{}
	done := make(chan struct{})
	for i := 0; i < 8; i++ {
		go func(i int) {
			defer func() { done <- struct{}{} }()
			s.setToken("tok")
			_ = s.token()
		}(i)
	}
	for i := 0; i < 8; i++ {
		<-done
	}
	if s.token() != "tok" {
		t.Fatalf("token() = %q, want %q", s.token(), "tok")
	}
}

// TestFSSessionReLoginCoalesces checks that reLogin is a no-op (does not
// call login(), which would hit the network) once the token has already
// moved on from the stale value it was given - this is the mechanism
// that stops every goroutine seeing a 401 at once from each trying to
// log in again.
func TestFSSessionReLoginCoalesces(t *testing.T) {
	s := &FSSession{}
	s.setToken("old")
	// Simulate another goroutine having already refreshed the token.
	s.setToken("new")
	if err := s.reLogin("old"); err != nil {
		t.Fatalf("reLogin(stale) with already-refreshed token should be a no-op, got err: %v", err)
	}
	if got := s.token(); got != "new" {
		t.Fatalf("token() after no-op reLogin = %q, want unchanged %q", got, "new")
	}
}
