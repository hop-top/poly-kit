package emailsink_test

import (
	"bufio"
	"context"
	"errors"
	"net"
	"testing"
	"time"

	emailsink "hop.top/kit/go/runtime/notify/sinks/email"
)

// stallServer accepts one connection and, when greet is set, sends the
// 220 greeting and then reads without ever answering. The connection
// stays open until the test ends.
func stallServer(t *testing.T, greet bool) (host string, port int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	done := make(chan struct{})
	t.Cleanup(func() { close(done); _ = ln.Close() })
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		if greet {
			_, _ = c.Write([]byte("220 stall ESMTP\r\n"))
			_, _ = bufio.NewReader(c).ReadString('\n') // EHLO, never answered
		}
		<-done
	}()
	a := ln.Addr().(*net.TCPAddr)
	return "127.0.0.1", a.Port
}

func sendWithin(t *testing.T, m emailsink.Mailer, ctx context.Context, limit time.Duration) (time.Duration, error) {
	t.Helper()
	msg := emailsink.Message{From: "a@b.io", To: []string{"c@d.io"}, Subject: "x", Body: "y"}
	start := time.Now()
	res := make(chan error, 1)
	go func() { res <- m.Send(ctx, msg) }()
	select {
	case err := <-res:
		return time.Since(start), err
	case <-time.After(limit):
		t.Fatalf("Send still blocked after %v: ctx deadline not applied to the conversation", limit)
		return 0, nil
	}
}

func TestSMTPMailer_StalledServer_ReturnsAtDeadline(t *testing.T) {
	t.Parallel()
	for name, greet := range map[string]bool{"no greeting": false, "after greeting": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			host, port := stallServer(t, greet)
			m := emailsink.NewSMTPMailer(host, port)
			ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
			defer cancel()
			took, err := sendWithin(t, m, ctx, 5*time.Second)
			if err == nil {
				t.Fatal("expected error from stalled server")
			}
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("err = %v; want errors.Is(DeadlineExceeded)", err)
			}
			if took > 3*time.Second {
				t.Errorf("took %v; want near the 300ms deadline", took)
			}
		})
	}
}

func TestSMTPMailer_CancelWithoutDeadline_Unblocks(t *testing.T) {
	t.Parallel()
	host, port := stallServer(t, true)
	m := emailsink.NewSMTPMailer(host, port)
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(200*time.Millisecond, cancel)
	_, err := sendWithin(t, m, ctx, 5*time.Second)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v; want errors.Is(Canceled)", err)
	}
}

func TestSMTPMailer_DialFunc_Used(t *testing.T) {
	t.Parallel()
	boom := errors.New("custom dial reached")
	var got string
	m := emailsink.NewSMTPMailer("smtp.example.invalid", 2525,
		emailsink.WithSMTPDialFunc(func(_ context.Context, network, addr string) (net.Conn, error) {
			got = network + " " + addr
			return nil, boom
		}),
	)
	err := m.Send(t.Context(), emailsink.Message{From: "a@b.io", To: []string{"c@d.io"}})
	if !errors.Is(err, emailsink.ErrSMTPDial) || !errors.Is(err, boom) {
		t.Fatalf("err = %v; want ErrSMTPDial wrapping the dial func's error", err)
	}
	if got != "tcp smtp.example.invalid:2525" {
		t.Errorf("dial got %q", got)
	}
}
