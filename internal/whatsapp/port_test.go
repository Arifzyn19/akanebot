package whatsapp

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeNetErr struct{}

func (fakeNetErr) Error() string   { return "network is unreachable" }
func (fakeNetErr) Timeout() bool   { return false }
func (fakeNetErr) Temporary() bool { return true }

func TestClassify(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want Failure
	}{
		{"nil", nil, FailureNone},
		{"network", fakeNetErr{}, FailureTransient},
		{"canceled", context.Canceled, FailureTransient},
		{"deadline", context.DeadlineExceeded, FailureTransient},
		{"unknown", errors.New("boom"), FailurePermanent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Classify(tc.err); got != tc.want {
				t.Fatalf("Classify = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSafeReasonHidesRawError(t *testing.T) {
	reason := SafeReason(errors.New("phone number +12345 rejected"))
	if strings.Contains(reason, "12345") {
		t.Fatalf("reason leaks error detail: %q", reason)
	}
}

func TestStateTrackerConcurrentReads(t *testing.T) {
	var tr stateTracker
	tr.set(StateDisconnected, "", "")

	done := make(chan struct{})
	go func() {
		for i := 0; i < 1000; i++ {
			tr.set(StateConnecting, "", "")
			tr.set(StateConnected, "123@s.whatsapp.net", "")
		}
		close(done)
	}()

	for i := 0; i < 1000; i++ {
		st := tr.get()
		if st.State == "" {
			t.Fatal("empty state observed")
		}
		if st.Since.IsZero() {
			t.Fatal("zero timestamp observed")
		}
	}
	<-done

	st := tr.get()
	if st.State != StateConnected || st.JID != "123@s.whatsapp.net" {
		t.Fatalf("unexpected final status: %+v", st)
	}
	if time.Since(st.Since) > time.Minute {
		t.Fatalf("unexpected Since: %v", st.Since)
	}
}
