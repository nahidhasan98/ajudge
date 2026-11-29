// Package mail sends email in the background so a slow SMTP server never
// holds up an HTTP request.
package mail

import (
	"context"
	"fmt"
	"log/slog"
	"net/smtp"
	"strings"
	"sync"
	"time"
)

// Message is a plain-text email.
type Message struct {
	To      string
	Subject string
	Body    string
}

// Sender delivers one message.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// SMTP sends through an SMTP server, upgrading to TLS with STARTTLS when
// the server offers it (e.g. smtp.gmail.com:587).
type SMTP struct {
	Addr     string // host:port
	Username string
	Password string
	From     string
}

func (s SMTP) Send(_ context.Context, m Message) error {
	host := s.Addr
	if i := strings.LastIndex(host, ":"); i >= 0 {
		host = host[:i]
	}
	var auth smtp.Auth
	if s.Username != "" {
		auth = smtp.PlainAuth("", s.Username, s.Password, host)
	}
	msg := "From: " + s.From + "\r\n" +
		"To: " + m.To + "\r\n" +
		"Subject: " + m.Subject + "\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n\r\n" +
		strings.ReplaceAll(m.Body, "\n", "\r\n")
	return smtp.SendMail(s.Addr, auth, s.From, []string{m.To}, []byte(msg))
}

// LogSender writes messages to the log instead of sending them; used in
// development when no SMTP server is configured.
type LogSender struct{ Log *slog.Logger }

func (l LogSender) Send(ctx context.Context, m Message) error {
	l.Log.InfoContext(ctx, "email (not sent: SMTP not configured)", "to", m.To, "subject", m.Subject, "body", m.Body)
	return nil
}

// Queue sends messages from one background goroutine. Enqueue never blocks;
// when the buffer is full the message is dropped and logged.
type Queue struct {
	sender  Sender
	log     *slog.Logger
	ch      chan Message
	done    chan struct{}
	closeMu sync.Once
}

const sendTimeout = 30 * time.Second

// NewQueue starts the worker goroutine. Call Close on shutdown.
func NewQueue(sender Sender, log *slog.Logger, size int) *Queue {
	q := &Queue{sender: sender, log: log, ch: make(chan Message, size), done: make(chan struct{})}
	go q.run()
	return q
}

func (q *Queue) run() {
	defer close(q.done)
	for m := range q.ch {
		ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
		if err := q.sender.Send(ctx, m); err != nil {
			q.log.Error("sending email failed", "to", m.To, "subject", m.Subject, "err", err)
		}
		cancel()
	}
}

// Enqueue schedules a message; it reports false if the queue is full.
func (q *Queue) Enqueue(to, subject, body string) bool {
	select {
	case q.ch <- Message{To: to, Subject: subject, Body: body}:
		return true
	default:
		q.log.Error("email queue full; message dropped", "to", to, "subject", subject)
		return false
	}
}

// Close stops accepting messages and waits (up to ctx) for queued ones.
func (q *Queue) Close(ctx context.Context) error {
	q.closeMu.Do(func() { close(q.ch) })
	select {
	case <-q.done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("mail: %d messages not sent: %w", len(q.ch), ctx.Err())
	}
}
