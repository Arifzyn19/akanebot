package httpapi

import (
	"errors"
	"testing"
	"time"
)

func newTestTickets() *Tickets {
	t := NewTickets(time.Minute)
	t.now = func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }
	return t
}

func TestTicketMintAndRedeemOnce(t *testing.T) {
	tickets := newTestTickets()

	if _, err := tickets.Mint(nil); !errors.Is(err, ErrTicketTopics) {
		t.Fatalf("empty topics = %v", err)
	}
	if _, err := tickets.Mint([]string{"bogus"}); !errors.Is(err, ErrTicketTopics) {
		t.Fatalf("unknown topic = %v", err)
	}
	if _, err := tickets.Mint([]string{"message", "message"}); !errors.Is(err, ErrTicketTopics) {
		t.Fatalf("duplicate topic = %v", err)
	}

	ticket, err := tickets.Mint([]string{"message", "group"})
	if err != nil {
		t.Fatal(err)
	}
	if len(ticket.Value) != 43 {
		t.Fatalf("ticket length = %d", len(ticket.Value))
	}

	redeemed, err := tickets.Redeem(ticket.Value)
	if err != nil {
		t.Fatal(err)
	}
	if len(redeemed.Topics) != 2 || redeemed.Topics[1] != "group" {
		t.Fatalf("topics = %v", redeemed.Topics)
	}
	// One-time: a second redeem fails.
	if _, err := tickets.Redeem(ticket.Value); !errors.Is(err, ErrTicketInvalid) {
		t.Fatalf("second redeem = %v", err)
	}
}

func TestTicketExpiryAndSweep(t *testing.T) {
	tickets := newTestTickets()
	ticket, err := tickets.Mint([]string{"receipt"})
	if err != nil {
		t.Fatal(err)
	}
	tickets.now = func() time.Time { return time.Date(2026, 1, 2, 3, 5, 10, 0, time.UTC) } // +65s

	if _, err := tickets.Redeem(ticket.Value); !errors.Is(err, ErrTicketInvalid) {
		t.Fatalf("expired ticket = %v", err)
	}

	// Sweep drops expired entries so the map does not grow forever.
	fresh, err := tickets.Mint([]string{"message"})
	if err != nil {
		t.Fatal(err)
	}
	tickets.Sweep()
	if _, ok := tickets.entries[fresh.Value]; !ok {
		t.Fatal("sweep dropped a live ticket")
	}
	if _, ok := tickets.entries[ticket.Value]; ok {
		t.Fatal("sweep kept the redeemed ticket")
	}
}

func TestTicketMintRequiresTopicsWithinLimit(t *testing.T) {
	tickets := newTestTickets()
	many := []string{"message", "receipt", "group", "connection", "message", "group", "receipt", "connection", "message"}
	if _, err := tickets.Mint(many); !errors.Is(err, ErrTicketTopics) {
		t.Fatalf("nine topics = %v", err)
	}
}
