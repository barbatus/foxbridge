package bridge

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/VulpineOS/foxbridge/pkg/cdp"
)

func scopedBridge() (*Bridge, *mockBackend, *cdp.Connection) {
	b, mb := newTestBridge()
	b.sessions.Add(&cdp.SessionInfo{SessionID: "mine", TargetID: "t-mine", Type: "page", BrowserContextID: "ctx-a"})
	b.sessions.Add(&cdp.SessionInfo{SessionID: "theirs", TargetID: "t-theirs", Type: "page", BrowserContextID: "ctx-b"})
	return b, mb, &cdp.Connection{ContextScope: "ctx-a"}
}

func TestCheckScope(t *testing.T) {
	b, _, conn := scopedBridge()
	cases := []struct {
		session, method string
		allowed         bool
	}{
		{"mine", "Page.navigate", true},
		{"theirs", "Page.navigate", false},
		{"unknown", "Page.navigate", false},
		{"", "Target.getTargets", true},
		{"", "Target.createBrowserContext", false},
		{"", "Target.disposeBrowserContext", false},
		{"", "Browser.close", false},
		{"mine", "Browser.close", false},
		{"mine", "Target.disposeBrowserContext", false},
		{"", "Network.getCookies", false}, // would read the default context
		{"mine", "Network.getCookies", true},
		{"mine", "Foxbridge.click", true},
	}
	for _, c := range cases {
		err := b.checkScope(conn, &cdp.Message{SessionID: c.session, Method: c.method})
		if (err == nil) != c.allowed {
			t.Errorf("%s on session %q: allowed=%v, want %v", c.method, c.session, err == nil, c.allowed)
		}
	}
	// Unrestricted connections are untouched.
	if err := b.checkScope(nil, &cdp.Message{Method: "Browser.close"}); err != nil {
		t.Errorf("unscoped connection was restricted: %v", err)
	}
}

func TestScopedTargetHandlers(t *testing.T) {
	b, mb, conn := scopedBridge()

	result, cdpErr := b.handleTarget(conn, &cdp.Message{Method: "Target.getTargets"})
	if cdpErr != nil {
		t.Fatal(cdpErr.Message)
	}
	if s := string(result); !strings.Contains(s, "t-mine") || strings.Contains(s, "t-theirs") {
		t.Errorf("getTargets leaked or lost targets: %s", s)
	}

	for _, method := range []string{"Target.attachToTarget", "Target.closeTarget", "Target.getTargetInfo"} {
		_, cdpErr := b.handleTarget(conn, &cdp.Message{Method: method, Params: json.RawMessage(`{"targetId":"t-theirs"}`)})
		if cdpErr == nil {
			t.Errorf("%s reached a target in another context", method)
		}
	}

	// createTarget is forced into the connection's context, whatever is asked.
	mb.SetResponse("", "Browser.newPage", json.RawMessage(`{"targetId":"new"}`), nil)
	if _, cdpErr := b.handleTarget(conn, &cdp.Message{
		Method: "Target.createTarget",
		Params: json.RawMessage(`{"url":"about:blank","browserContextId":"ctx-b"}`),
	}); cdpErr != nil {
		t.Fatal(cdpErr.Message)
	}
	call, _ := mb.LastCall()
	if !strings.Contains(string(call.Params), `"ctx-a"`) {
		t.Errorf("createTarget params = %s, want browserContextId ctx-a", call.Params)
	}
}
