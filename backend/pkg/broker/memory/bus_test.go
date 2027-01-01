package memory

import (
	"strconv"
	"sync"
	"testing"
)

func receive(t *testing.T, s *Subscription) string {
	t.Helper()
	select {
	case m := <-s.Messages():
		return string(m)
	default:
		t.Fatal("expected a message")
		return ""
	}
}

func TestPublishReachesOnlySubscribersOfTheTopic(t *testing.T) {
	b := NewBus()
	a1, a2, other := b.Subscribe("a", 1), b.Subscribe("a", 1), b.Subscribe("b", 1)
	b.Publish("a", []byte("x"))
	if receive(t, a1) != "x" || receive(t, a2) != "x" {
		t.Error("both subscribers must get the message")
	}
	if len(other.Messages()) != 0 {
		t.Error("another topic got the message")
	}
}

func TestSlowSubscriberKeepsTheLatestMessages(t *testing.T) {
	b := NewBus()
	s := b.Subscribe("a", 2)
	for i := range 5 {
		b.Publish("a", []byte(strconv.Itoa(i)))
	}
	if first, second := receive(t, s), receive(t, s); first != "3" || second != "4" {
		t.Errorf("got %s, %s, want 3, 4", first, second)
	}
}

func TestCloseStopsDeliveryAndFreesTheTopic(t *testing.T) {
	b := NewBus()
	s := b.Subscribe("a", 1)
	s.Close()
	s.Close()
	b.Publish("a", []byte("x"))
	if len(s.Messages()) != 0 || len(b.subs) != 0 {
		t.Error("closed subscription still registered")
	}
}

func TestConcurrentUse(t *testing.T) {
	b := NewBus()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 200 {
				s := b.Subscribe("a", 1)
				b.Publish("a", []byte("x"))
				<-s.Messages()
				s.Close()
			}
		})
	}
	wg.Wait()
}
