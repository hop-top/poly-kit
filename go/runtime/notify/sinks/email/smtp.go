package emailsink

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"hop.top/kit/go/core/netpolicy"
)

// ErrSMTPDial is returned when the underlying network dial fails.
var ErrSMTPDial = errors.New("emailsink: smtp dial failed")

// smtpMailer is a Mailer backed by net/smtp. It dials lazily on every
// Send — no connection pooling, by design (keep the reference impl
// simple per the kit-notify scope).
type smtpMailer struct {
	host   string
	port   int
	auth   smtp.Auth
	useTLS bool   // STARTTLS opportunistic upgrade
	from   string // default From when Message.From is empty
	tlsCfg *tls.Config
	dialer *net.Dialer // overridable for tests; nil → default with timeout
	dial   func(ctx context.Context, network, addr string) (net.Conn, error)
}

// smtpOpts is the option bag mutated by SMTPOption closures.
type smtpOpts struct {
	auth   smtp.Auth
	useTLS bool
	from   string
	tlsCfg *tls.Config
	dialer *net.Dialer
	dial   func(ctx context.Context, network, addr string) (net.Conn, error)
}

// SMTPOption configures NewSMTPMailer.
type SMTPOption func(*smtpOpts)

// WithSMTPAuth configures PLAIN authentication with the given
// credentials. The host argument used at Send time is also passed to
// smtp.PlainAuth as the identity host.
func WithSMTPAuth(username, password string) SMTPOption {
	return func(o *smtpOpts) {
		o.auth = plainAuthHolder{username: username, password: password}
	}
}

// WithSMTPTLS enables opportunistic STARTTLS. When enabled, Send
// performs the standard SMTP STARTTLS upgrade against the server and
// errors if the server does not advertise the extension. Default
// false.
func WithSMTPTLS(enabled bool) SMTPOption {
	return func(o *smtpOpts) { o.useTLS = enabled }
}

// WithSMTPFrom sets a default From address used when Message.From is
// empty.
func WithSMTPFrom(addr string) SMTPOption {
	return func(o *smtpOpts) { o.from = addr }
}

// WithSMTPTLSConfig overrides the TLS config used by STARTTLS.
// Defaults to &tls.Config{ServerName: host}.
func WithSMTPTLSConfig(cfg *tls.Config) SMTPOption {
	return func(o *smtpOpts) { o.tlsCfg = cfg }
}

// WithSMTPDialer overrides the net.Dialer used for the underlying
// TCP connection. Tests use this to inject deadlines.
func WithSMTPDialer(d *net.Dialer) SMTPOption {
	return func(o *smtpOpts) { o.dialer = d }
}

// WithSMTPDialFunc overrides how the TCP connection is opened, for
// callers that route egress through their own dialer (proxy, tunnel,
// netpolicy-aware dialer). It takes precedence over WithSMTPDialer.
// The function is still wrapped by netpolicy.GuardDial, so --offline
// refusals apply to it too.
func WithSMTPDialFunc(dial func(ctx context.Context, network, addr string) (net.Conn, error)) SMTPOption {
	return func(o *smtpOpts) { o.dial = dial }
}

// NewSMTPMailer returns a Mailer that dials host:port lazily on every
// Send. No connection pooling. When WithSMTPTLS is set, the mailer
// runs the standard STARTTLS handshake before authenticating.
func NewSMTPMailer(host string, port int, options ...SMTPOption) Mailer {
	o := smtpOpts{}
	for _, opt := range options {
		opt(&o)
	}
	m := &smtpMailer{
		host:   host,
		port:   port,
		auth:   o.auth,
		useTLS: o.useTLS,
		from:   o.from,
		tlsCfg: o.tlsCfg,
		dialer: o.dialer,
		dial:   o.dial,
	}
	// Resolve PLAIN-auth holder lazily so we can stamp the host.
	if h, ok := m.auth.(plainAuthHolder); ok {
		m.auth = smtp.PlainAuth("", h.username, h.password, host)
	}
	return m
}

// plainAuthHolder defers building the smtp.Auth so we know the host.
type plainAuthHolder struct {
	username, password string
}

// Start / Next satisfy smtp.Auth so the holder can be safely stored
// even if the lazy resolution path is bypassed; it never authenticates
// successfully (the protocol negotiation is handled by smtp.PlainAuth
// once the host is known). NewSMTPMailer always rewrites the holder
// before returning.
func (plainAuthHolder) Start(_ *smtp.ServerInfo) (string, []byte, error) {
	return "", nil, errors.New("emailsink: plain auth not finalized")
}

func (plainAuthHolder) Next(_ []byte, _ bool) ([]byte, error) {
	return nil, errors.New("emailsink: plain auth not finalized")
}

// Send dials the configured host:port, optionally negotiates
// STARTTLS, authenticates, and submits the rendered Message. Honors
// ctx cancellation and deadline to the whole conversation: the dial,
// the greeting, STARTTLS, AUTH, and every command and reply. A stalled
// server fails the send at the deadline; ctx.Err() stays matchable.
func (m *smtpMailer) Send(ctx context.Context, msg Message) error {
	from := msg.From
	if from == "" {
		from = m.from
	}
	if from == "" {
		return errors.New("emailsink: empty From address")
	}
	if len(msg.To) == 0 {
		return errors.New("emailsink: empty To list")
	}

	addr := net.JoinHostPort(m.host, strconv.Itoa(m.port))

	dialer := m.dialer
	if dialer == nil {
		dialer = &net.Dialer{Timeout: 30 * time.Second}
	}

	// SMTP is raw-dial egress: net/http never sees it, so netpolicy.Install
	// cannot cover it. A *net.Dialer cannot be made policy-aware either —
	// DialContext is a method, not a replaceable field — so the guard wraps
	// the dial function here, at the one place the socket is opened.
	// WithSMTPDialer keeps taking a *net.Dialer; the injected dialer is
	// still honored, just no longer able to bypass --offline.
	dial := m.dial
	if dial == nil {
		dial = dialer.DialContext
	}
	conn, err := netpolicy.GuardDial(dial)(ctx, "tcp", addr)
	if err != nil {
		// Both sentinels stay matchable: callers already branch on
		// ErrSMTPDial, and an --offline refusal must remain reachable
		// through errors.Is(err, netpolicy.ErrOffline).
		return fmt.Errorf("%w: %w", ErrSMTPDial, err)
	}

	// net/smtp has no context support: bound every read and write on the
	// socket by ctx. A deadline applies directly; a cancel without one
	// expires the socket at once. The deadline survives STARTTLS because
	// the TLS conn wraps this one.
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })
	defer stop()
	// ctxErr keeps ctx.Err() matchable when the deadline surfaces as an
	// i/o timeout from the socket.
	ctxErr := func(err error) error {
		if err == nil {
			return nil
		}
		cerr := ctx.Err()
		if cerr == nil {
			// The socket deadline can fire a hair before ctx's own timer.
			if dl, ok := ctx.Deadline(); ok && !time.Now().Before(dl) {
				cerr = context.DeadlineExceeded
			}
		}
		if cerr != nil && !errors.Is(err, cerr) {
			return fmt.Errorf("%w: %w", cerr, err)
		}
		return err
	}

	c, err := smtp.NewClient(conn, m.host)
	if err != nil {
		_ = conn.Close()
		return ctxErr(fmt.Errorf("emailsink: smtp client: %w", err))
	}
	defer func() { _ = c.Close() }()

	if m.useTLS {
		ok, _ := c.Extension("STARTTLS")
		if !ok {
			return errors.New("emailsink: server does not advertise STARTTLS")
		}
		cfg := m.tlsCfg
		if cfg == nil {
			cfg = &tls.Config{ServerName: m.host}
		}
		if err := c.StartTLS(cfg); err != nil {
			return ctxErr(fmt.Errorf("emailsink: starttls: %w", err))
		}
	}

	if m.auth != nil {
		if ok, _ := c.Extension("AUTH"); ok {
			if err := c.Auth(m.auth); err != nil {
				return ctxErr(fmt.Errorf("emailsink: auth: %w", err))
			}
		}
	}

	if err := c.Mail(from); err != nil {
		return ctxErr(fmt.Errorf("emailsink: MAIL FROM: %w", err))
	}
	for _, to := range msg.To {
		if err := c.Rcpt(to); err != nil {
			return ctxErr(fmt.Errorf("emailsink: RCPT TO %q: %w", to, err))
		}
	}

	w, err := c.Data()
	if err != nil {
		return ctxErr(fmt.Errorf("emailsink: DATA: %w", err))
	}
	if _, err := w.Write(buildRFC822(from, msg)); err != nil {
		_ = w.Close()
		return ctxErr(fmt.Errorf("emailsink: write body: %w", err))
	}
	if err := w.Close(); err != nil {
		return ctxErr(fmt.Errorf("emailsink: close body: %w", err))
	}

	return ctxErr(c.Quit())
}

// buildRFC822 assembles a minimal RFC 822 message: From, To, Subject,
// Content-Type, blank line, body. Headers are kept ASCII; callers
// needing internationalised subjects should pre-encode them with the
// MIME encoded-word form.
func buildRFC822(from string, msg Message) []byte {
	ct := msg.ContentType
	if ct == "" {
		ct = DefaultContentType
	}
	var b strings.Builder
	b.WriteString("From: ")
	b.WriteString(from)
	b.WriteString("\r\n")
	b.WriteString("To: ")
	b.WriteString(strings.Join(msg.To, ", "))
	b.WriteString("\r\n")
	b.WriteString("Subject: ")
	b.WriteString(msg.Subject)
	b.WriteString("\r\n")
	b.WriteString("Content-Type: ")
	b.WriteString(ct)
	b.WriteString("\r\n")
	b.WriteString("\r\n")
	b.WriteString(msg.Body)
	return []byte(b.String())
}
