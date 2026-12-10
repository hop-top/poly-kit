// Command gonode is the Go peer of the bus network cross-language
// harness. It runs one bus with a NetworkAdapter, either serving peers
// (-mode hub) or dialing one (-mode client), and talks JSON lines:
//
//   - stdout: {"event":"ready","url":...} once serving or connected, then
//     {"event":"got","topic":...,"source":...,"payload":...} for every
//     event its bus delivers, local publishes included (plus
//     workspace_id, subject and extensions when the event has them);
//   - stdin: {"cmd":"publish","topic":...,"source":...,"payload":...}
//     publishes on its bus (workspace_id, subject and extensions are
//     optional); {"cmd":"drop"} closes every accepted connection;
//     {"cmd":"hold"} makes the next handshakes wait at auth until
//     {"cmd":"release"}; {"cmd":"quit"} or EOF closes and exits.
//
// The Rust side drives it from tests/bus_network_crosslang.rs.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"hop.top/kit/go/runtime/bus"
)

type command struct {
	Cmd         string         `json:"cmd"`
	Topic       string         `json:"topic"`
	Source      string         `json:"source"`
	Payload     any            `json:"payload"`
	WorkspaceID string         `json:"workspace_id"`
	Subject     string         `json:"subject"`
	Extensions  map[string]any `json:"extensions"`
}

var outMu sync.Mutex

// gate lets a test hold handshakes at the auth step: armed, Verify
// blocks until release. It wraps the shared-token authenticator.
type gate struct {
	bus.StaticTokenAuth
	mu sync.Mutex
	ch chan struct{}
}

func (g *gate) Verify(token string) error {
	g.mu.Lock()
	ch := g.ch
	g.mu.Unlock()
	if ch != nil {
		<-ch
	}
	return g.StaticTokenAuth.Verify(token)
}

func (g *gate) hold() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.ch == nil {
		g.ch = make(chan struct{})
	}
}

func (g *gate) release() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.ch != nil {
		close(g.ch)
		g.ch = nil
	}
}

// conns remembers the connections a listener accepted, so a test can
// drop them as a network failure would.
type conns struct {
	net.Listener
	mu  sync.Mutex
	all []net.Conn
}

func (l *conns) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err == nil {
		l.mu.Lock()
		l.all = append(l.all, c)
		l.mu.Unlock()
	}
	return c, err
}

func (l *conns) drop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, c := range l.all {
		_ = c.Close()
	}
	l.all = nil
}

func emit(v map[string]any) {
	b, _ := json.Marshal(v)
	outMu.Lock()
	defer outMu.Unlock()
	_, _ = os.Stdout.Write(append(b, '\n'))
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "gonode:", err)
		os.Exit(1)
	}
}

func run() error {
	mode := flag.String("mode", "hub", "hub or client")
	listen := flag.String("listen", "127.0.0.1:0", "hub: listen address")
	connect := flag.String("connect", "", "client: peer URL")
	origin := flag.String("origin", "", "origin id")
	token := flag.String("token", "", "shared auth token")
	relay := flag.Bool("relay", false, "hub: relay between peers")
	frames := flag.String("frames", "kit", "outbound frame format: kit or cloudevents")
	logSize := flag.Int("log", 0, "stream log size in entries (0: the default)")
	flag.Parse()

	b := bus.New()
	var opts []bus.NetworkOption
	if *origin != "" {
		opts = append(opts, bus.WithOriginID(*origin))
	}
	var g *gate
	if *token != "" {
		g = &gate{StaticTokenAuth: bus.StaticTokenAuth{Token_: *token}}
		opts = append(opts, bus.WithAuth(g))
	}
	if *logSize > 0 {
		opts = append(opts, bus.WithStreamLog(*logSize))
	}
	opts = append(opts, bus.WithRelay(*relay))
	switch *frames {
	case "kit":
	case "cloudevents":
		opts = append(opts, bus.WithFrameFormat(bus.FrameCloudEvents))
	default:
		return errors.New("unknown -frames " + *frames)
	}
	n := bus.NewNetworkAdapter(b, opts...)

	b.Subscribe("#", func(_ context.Context, e bus.Event) error {
		if strings.HasPrefix(string(e.Topic), "kit.runtime.") {
			return nil
		}
		got := map[string]any{"event": "got", "topic": string(e.Topic), "source": e.Source, "payload": e.Payload}
		if e.WorkspaceID != "" {
			got["workspace_id"] = e.WorkspaceID
		}
		if e.Subject != "" {
			got["subject"] = e.Subject
		}
		if len(e.Extensions) > 0 {
			got["extensions"] = e.Extensions
		}
		emit(got)
		return nil
	})

	var (
		srv *http.Server
		ln  *conns
	)
	switch *mode {
	case "hub":
		l, err := net.Listen("tcp", *listen)
		if err != nil {
			return err
		}
		ln = &conns{Listener: l}
		srv = &http.Server{Handler: n.Handler(), ReadHeaderTimeout: 10 * time.Second}
		go func() { _ = srv.Serve(ln) }()
		emit(map[string]any{"event": "ready", "url": "ws://" + ln.Addr().String() + "/"})
	case "client":
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := n.Connect(ctx, *connect)
		cancel()
		if err != nil {
			return err
		}
		emit(map[string]any{"event": "ready", "url": *connect})
	default:
		return errors.New("unknown -mode " + *mode)
	}

	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		var c command
		if err := json.Unmarshal(sc.Bytes(), &c); err != nil {
			return err
		}
		if c.Cmd == "quit" {
			break
		}
		switch c.Cmd {
		case "drop":
			if ln != nil {
				ln.drop()
			}
		case "hold":
			if g != nil {
				g.hold()
			}
		case "release":
			if g != nil {
				g.release()
			}
		}
		if c.Cmd == "publish" {
			e := bus.NewEvent(bus.Topic(c.Topic), c.Source, c.Payload)
			// JSON numbers decode as float64; extensions take integers.
			for k, v := range c.Extensions {
				if f, ok := v.(float64); ok && f == float64(int(f)) {
					c.Extensions[k] = int(f)
				}
			}
			e.WorkspaceID, e.Subject, e.Extensions = c.WorkspaceID, c.Subject, c.Extensions
			_ = b.Publish(context.Background(), e)
		}
	}
	_ = n.Close()
	if srv != nil {
		_ = srv.Close()
	}
	return b.Close(context.Background())
}
