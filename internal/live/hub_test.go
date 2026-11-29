package live

import "testing"

func TestHubDeliversByTopic(t *testing.T) {
	h := NewHub[int](4)
	a, cancelA := h.Subscribe("user:1")
	b, cancelB := h.Subscribe("user:2")
	defer cancelB()

	h.Publish(10, "user:1")
	h.Publish(20, "user:2", "contest:9")

	if got := <-a; got != 10 {
		t.Fatalf("a got %d", got)
	}
	if got := <-b; got != 20 {
		t.Fatalf("b got %d", got)
	}
	select {
	case v := <-a:
		t.Fatalf("a got unexpected %d", v)
	default:
	}

	cancelA()
	cancelA() // safe to call twice
	if _, open := <-a; open {
		t.Fatal("channel not closed after cancel")
	}
	if h.Subscribers("user:1") != 0 {
		t.Fatal("subscriber not removed")
	}
	h.Publish(30, "user:1") // no subscribers: must not panic
}

func TestHubDropsForSlowSubscriber(t *testing.T) {
	h := NewHub[int](1)
	ch, cancel := h.Subscribe("t")
	defer cancel()
	h.Publish(1, "t")
	h.Publish(2, "t") // buffer full: dropped, must not block
	if got := <-ch; got != 1 {
		t.Fatalf("got %d", got)
	}
}
