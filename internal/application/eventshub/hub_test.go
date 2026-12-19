package eventshub

import (
	"errors"
	"testing"
)

func env(topic Topic) Envelope { return Envelope{Type: topic, ID: "1"} }

func TestSubscribeValidates(t *testing.T) {
	h := New(Config{MaxTopic: 2})

	if _, err := h.Subscribe(nil); !errors.Is(err, ErrNoTopics) {
		t.Fatalf("empty = %v", err)
	}
	if _, err := h.Subscribe([]Topic{TopicMessage, "bogus"}); !errors.Is(err, ErrUnknownTopic) {
		t.Fatalf("unknown = %v", err)
	}
	if _, err := h.Subscribe([]Topic{TopicMessage, TopicMessage}); !errors.Is(err, ErrDuplicateTopic) {
		t.Fatalf("duplicate = %v", err)
	}
	if _, err := h.Subscribe([]Topic{TopicMessage, TopicGroup, TopicReceipt}); !errors.Is(err, ErrTooManyTopics) {
		t.Fatalf("too many = %v", err)
	}
	if _, err := h.Subscribe([]Topic{TopicMessage, TopicGroup}); err != nil {
		t.Fatal(err)
	}
}

func TestPublishFiltersByTopic(t *testing.T) {
	h := New(Config{})
	sub, err := h.Subscribe([]Topic{TopicMessage})
	if err != nil {
		t.Fatal(err)
	}
	h.Publish(env(TopicGroup)) // not subscribed: dropped silently
	h.Publish(env(TopicMessage))

	got := <-sub.Events()
	if got.Type != TopicMessage {
		t.Fatalf("got = %+v", got)
	}
	select {
	case extra := <-sub.Events():
		t.Fatalf("unexpected extra event: %+v", extra)
	default:
	}
}

func TestSlowClientDisconnected(t *testing.T) {
	h := New(Config{Queue: 2, MaxDrops: 3})
	sub, err := h.Subscribe([]Topic{TopicMessage})
	if err != nil {
		t.Fatal(err)
	}
	// Fill the queue, then drop until the threshold closes the subscription.
	for i := 0; i < 2; i++ {
		h.Publish(env(TopicMessage))
	}
	for i := 0; i < 3; i++ {
		h.Publish(env(TopicMessage))
	}
	if h.Count() != 0 {
		t.Fatalf("slow client survived: count = %d", h.Count())
	}
	// Drain: exactly the buffered events, then a closed channel.
	n := 0
	for range sub.Events() {
		n++
	}
	if n != 2 {
		t.Fatalf("drained %d, want 2 buffered events", n)
	}
}

func TestUnsubscribeClosesOnce(t *testing.T) {
	h := New(Config{})
	sub, _ := h.Subscribe([]Topic{TopicMessage})
	h.Unsubscribe(sub)
	h.Unsubscribe(sub) // second call must not panic on double close

	if _, ok := <-sub.Events(); ok {
		t.Fatal("channel not closed")
	}
	if h.Count() != 0 {
		t.Fatalf("count = %d", h.Count())
	}
}

func TestCloseEndsSubscribers(t *testing.T) {
	h := New(Config{})
	sub, _ := h.Subscribe([]Topic{TopicReceipt})
	h.Close()
	if _, ok := <-sub.Events(); ok {
		t.Fatal("channel not closed")
	}
	if _, err := h.Subscribe([]Topic{TopicMessage}); !errors.Is(err, ErrClosed) {
		t.Fatalf("subscribe after close = %v", err)
	}
}
