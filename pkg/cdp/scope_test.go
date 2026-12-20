package cdp

import (
	"encoding/json"
	"testing"
)

func TestEventContext(t *testing.T) {
	sessions := NewSessionManager()
	sessions.Add(&SessionInfo{SessionID: "s-a", TargetID: "t-a", BrowserContextID: "ctx-a"})
	s := NewServer(0, nil, sessions)

	cases := []struct {
		name string
		msg  Message
		want string
	}{
		{"by session", Message{Method: "Page.loadEventFired", SessionID: "s-a"}, "ctx-a"},
		{"by targetInfo", Message{Method: "Target.targetCreated", Params: json.RawMessage(`{"targetInfo":{"targetId":"t-x","browserContextId":"ctx-b"}}`)}, "ctx-b"},
		{"by targetId", Message{Method: "Target.targetDestroyed", Params: json.RawMessage(`{"targetId":"t-a"}`)}, "ctx-a"},
		{"by sessionId param", Message{Method: "Target.detachedFromTarget", Params: json.RawMessage(`{"sessionId":"s-a"}`)}, "ctx-a"},
		// Unknown events reach no scoped connection.
		{"unknown session", Message{Method: "Page.loadEventFired", SessionID: "s-other"}, ""},
		{"browser-wide", Message{Method: "Browser.downloadWillBegin", Params: json.RawMessage(`{}`)}, ""},
	}
	for _, c := range cases {
		if got := s.eventContext(&c.msg); got != c.want {
			t.Errorf("%s: context %q, want %q", c.name, got, c.want)
		}
	}
}
