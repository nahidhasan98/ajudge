package mail

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"
)

type recorder struct {
	mu   sync.Mutex
	sent []Message
}

func (r *recorder) Send(_ context.Context, m Message) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = append(r.sent, m)
	return nil
}

func TestQueueDeliversBeforeClose(t *testing.T) {
	rec := &recorder{}
	q := NewQueue(rec, slog.New(slog.NewTextHandler(io.Discard, nil)), 10)
	for i := 0; i < 5; i++ {
		if !q.Enqueue("a@example.com", "hi", "body") {
			t.Fatal("enqueue failed")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := q.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if len(rec.sent) != 5 {
		t.Fatalf("sent %d, want 5", len(rec.sent))
	}
}
