package bridge

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/VulpineOS/foxbridge/pkg/cdp"
)

func TestCreateBrowserContextWithProxy(t *testing.T) {
	b, mb := newTestBridge()
	mb.SetResponse("", "Browser.createBrowserContext", json.RawMessage(`{"browserContextId":"ctx-1"}`), nil)

	_, cdpErr := b.handleTarget(nil, &cdp.Message{
		Method: "Target.createBrowserContext",
		Params: json.RawMessage(`{"proxyServer":"http://user:p%40ss_session-AB@proxy.test:1000","proxyBypassList":"localhost, *.internal"}`),
	})
	if cdpErr != nil {
		t.Fatal(cdpErr.Message)
	}
	calls := mb.CallsForMethod("Browser.setContextProxy")
	if len(calls) != 1 {
		t.Fatalf("setContextProxy calls = %d, want 1", len(calls))
	}
	var got map[string]interface{}
	json.Unmarshal(calls[0].Params, &got)
	want := map[string]interface{}{
		"browserContextId": "ctx-1", "type": "http", "host": "proxy.test", "port": float64(1000),
		"username": "user", "password": "p@ss_session-AB", "bypass": []interface{}{"localhost", "*.internal"},
	}
	for k, v := range want {
		if gotJSON, wantJSON := mustMarshal(got[k]), mustMarshal(v); string(gotJSON) != string(wantJSON) {
			t.Errorf("%s = %s, want %s", k, gotJSON, wantJSON)
		}
	}
}

func TestCreateBrowserContextWithoutProxy(t *testing.T) {
	b, mb := newTestBridge()
	if _, cdpErr := b.handleTarget(nil, &cdp.Message{Method: "Target.createBrowserContext"}); cdpErr != nil {
		t.Fatal(cdpErr.Message)
	}
	if n := len(mb.CallsForMethod("Browser.setContextProxy")); n != 0 {
		t.Errorf("setContextProxy called %d times without a proxy", n)
	}
}

func TestContextProxyParamsRejectsBadInput(t *testing.T) {
	for _, in := range []string{"proxy.test:1000", "ftp://proxy.test:21", "http://proxy.test", "http://:1000"} {
		if _, err := contextProxyParams(in, ""); err == nil || !strings.Contains(err.Message, "proxyServer") {
			t.Errorf("%q accepted", in)
		}
	}
}
