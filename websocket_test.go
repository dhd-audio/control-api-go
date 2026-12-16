package dhdcontrolapi

import "testing"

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
