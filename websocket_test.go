package dhdcontrolapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestReplyError(t *testing.T) {
	tests := []struct {
		name string
		msg  WebSocketMessage
		want WebSocketMessageError
	}{
		{
			name: "top-level error",
			msg: WebSocketMessage{
				Error: WebSocketMessageError{Code: 42, Message: "top-level"},
				Payload: map[string]any{
					"error": map[string]any{"code": 1300, "message": "invalid snapshot"},
				},
			},
			want: WebSocketMessageError{Code: 42, Message: "top-level"},
		},
		{
			name: "payload error",
			msg: WebSocketMessage{
				Method: "rpc",
				Payload: map[string]any{
					"method": "setsnapshot",
					"error":  map[string]any{"code": 1300, "message": "invalid snapshot"},
				},
			},
			want: WebSocketMessageError{Code: 1300, Message: "invalid snapshot"},
		},
		{
			name: "payload error with float code (as decoded from JSON)",
			msg: WebSocketMessage{
				Payload: map[string]any{
					"error": map[string]any{"code": float64(1300), "message": "invalid snapshot"},
				},
			},
			want: WebSocketMessageError{Code: 1300, Message: "invalid snapshot"},
		},
		{
			name: "payload without error",
			msg:  WebSocketMessage{Payload: map[string]any{"method": "setsnapshot"}},
			want: WebSocketMessageError{},
		},
		{
			name: "non-map payload",
			msg:  WebSocketMessage{Payload: "foo"},
			want: WebSocketMessageError{},
		},
		{
			name: "nil payload",
			msg:  WebSocketMessage{},
			want: WebSocketMessageError{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := replyError(tt.msg); got != tt.want {
				t.Errorf("replyError() = %+v, want %+v", got, tt.want)
			}
		})
	}

	got := replyError(tests[1].msg).Error()
	if want := "API error 1300: invalid snapshot"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

// newTestServer starts a WebSocket server that answers each request with the
// text returned by reply, after first sending a malformed (non-JSON) frame.
// Run is started with an event channel unless withEvents is false.
func newTestServer(t *testing.T, withEvents bool, reply func(msgID string) string) *WebSocket {
	t.Helper()
	upgrader := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		for {
			var req map[string]any
			if err := c.ReadJSON(&req); err != nil {
				return
			}
			msgID, _ := req["msgID"].(string)
			c.WriteMessage(websocket.TextMessage, []byte("not json"))
			c.WriteMessage(websocket.TextMessage, []byte(reply(msgID)))
		}
	}))
	t.Cleanup(srv.Close)

	ws := NewWebSocket(&ClientOptions{URL: srv.URL, WebSocketReplyTimeout: 2 * time.Second})
	if err := ws.Connect(); err != nil {
		t.Fatal(err)
	}
	var events chan any
	if withEvents {
		events = make(chan any, 100)
		go func() {
			for range events {
			}
		}()
	}
	go ws.Run(events)
	t.Cleanup(func() { ws.Close() })
	return ws
}

const rawTestResult = `{"snapshotdata":{"z":1,"a":1.50,"n":1e3,"check":"x"}}`

func rawTestReply(msgID string) string {
	return `{"method":"rpc","msgID":"` + msgID + `","success":true,` +
		`"payload":{"method":"getsnapshot","result":` + rawTestResult + `}}`
}

func TestRPCRaw(t *testing.T) {
	ws := newTestServer(t, true, rawTestReply)

	// Two calls: the malformed frame before each reply must be skipped
	for i := 0; i < 2; i++ {
		got, err := ws.RPCRaw("getsnapshot", map[string]any{"id": "1"})
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != rawTestResult {
			t.Errorf("RPCRaw() = %s, want %s", got, rawTestResult)
		}
	}
}

func TestRequestAndWaitRaw(t *testing.T) {
	var sent string
	ws := newTestServer(t, true, func(msgID string) string {
		sent = rawTestReply(msgID)
		return sent
	})

	reply, err := ws.RequestAndWait(NewRPCRequest("getsnapshot", nil))
	if err != nil {
		t.Fatal(err)
	}
	if string(reply.Raw) != sent {
		t.Errorf("Raw = %s, want %s", reply.Raw, sent)
	}
}

func TestRPCRawError(t *testing.T) {
	ws := newTestServer(t, true, func(msgID string) string {
		return `{"method":"rpc","msgID":"` + msgID + `","success":false,` +
			`"payload":{"method":"setsnapshot","error":{"code":1300,"message":"invalid snapshot"}}}`
	})

	_, err := ws.RPCRaw("setsnapshot", nil)
	if err == nil || err.Error() != "API error 1300: invalid snapshot" {
		t.Errorf("err = %v, want API error 1300: invalid snapshot", err)
	}
}

func TestRunWithoutEventChannel(t *testing.T) {
	ws := newTestServer(t, false, rawTestReply)

	got, err := ws.RPCRaw("getsnapshot", nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != rawTestResult {
		t.Errorf("RPCRaw() = %s, want %s", got, rawTestResult)
	}
}
