package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"hop.top/kit/engine/store"
	"hop.top/kit/go/runtime/bus"
	"hop.top/kit/go/transport/api"
)

// hubFrame is the wire envelope of the /events WebSocket.
type hubFrame struct {
	Type    string          `json:"type"`
	Topic   string          `json:"topic"`
	Payload json.RawMessage `json:"payload"`
}

func readFrame(t *testing.T, ctx context.Context, c *websocket.Conn) hubFrame {
	t.Helper()
	_, data, err := c.Read(ctx)
	if err != nil {
		t.Fatalf("read frame: %v", err)
	}
	var f hubFrame
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatalf("decode frame %q: %v", data, err)
	}
	return f
}

func newEventsServer(t *testing.T) *httptest.Server {
	t.Helper()
	ds, err := store.NewDocumentStore(filepath.Join(t.TempDir(), "documents.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ds.Close() })
	vds := store.NewVersionedDocumentStore(ds, store.NewInMemoryVersionStore())

	e := newEngine()
	t.Cleanup(e.bgCancel)
	router := api.NewRouter()
	registerDocumentRoutes(router, vds, e.bus)
	e.mountEventsHub(router)

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return srv
}

func TestEventsEndpoint_DeliversDocumentEvents(t *testing.T) {
	srv := newEventsServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	if f := readFrame(t, ctx, conn); f.Type != "welcome" {
		t.Fatalf("first frame = %+v, want welcome", f)
	}
	sub, _ := json.Marshal(hubFrame{Type: "subscribe", Topic: "kit.engine.document.*"})
	if err := conn.Write(ctx, websocket.MessageText, sub); err != nil {
		t.Fatal(err)
	}
	if f := readFrame(t, ctx, conn); f.Type != "ack" {
		t.Fatalf("frame = %+v, want ack", f)
	}

	post, err := http.Post(srv.URL+"/notes/", "application/json",
		bytes.NewReader([]byte(`{"id":"n1","title":"first"}`)))
	if err != nil {
		t.Fatal(err)
	}
	post.Body.Close()

	req, _ := http.NewRequest(http.MethodPut, srv.URL+"/notes/n1",
		bytes.NewReader([]byte(`{"id":"n1","title":"second"}`)))
	req.Header.Set("Content-Type", "application/json")
	put, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	put.Body.Close()

	del, _ := http.NewRequest(http.MethodDelete, srv.URL+"/notes/n1", nil)
	dr, err := http.DefaultClient.Do(del)
	if err != nil {
		t.Fatal(err)
	}
	dr.Body.Close()

	for _, want := range []bus.Topic{TopicDocumentCreated, TopicDocumentUpdated, TopicDocumentDeleted} {
		f := readFrame(t, ctx, conn)
		if f.Type != "message" || f.Topic != string(want) {
			t.Fatalf("frame = %+v, want message on %s", f, want)
		}
		var p DocumentEventPayload
		if err := json.Unmarshal(f.Payload, &p); err != nil {
			t.Fatal(err)
		}
		if p.Type != "notes" || p.ID != "n1" {
			t.Fatalf("%s payload = %+v, want notes/n1", want, p)
		}
	}
}
