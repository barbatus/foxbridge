package bridge

import (
	"encoding/json"
	"fmt"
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

func TestCreateBrowserContextWithIdentity(t *testing.T) {
	b, mb := newTestBridge()
	mb.SetResponse("", "Browser.createBrowserContext", json.RawMessage(`{"browserContextId":"ctx-1"}`), nil)

	_, cdpErr := b.handleTarget(nil, &cdp.Message{
		Method: "Target.createBrowserContext",
		Params: json.RawMessage(`{"proxyServer":"http://u:p@proxy.test:1000","userAgent":"UA/1","timezoneId":"Europe/Warsaw",
			"locale":"pl-PL","viewport":{"width":1366,"height":740},"initScripts":["window.a=1","window.b=2"]}`),
	})
	if cdpErr != nil {
		t.Fatal(cdpErr.Message)
	}
	want := map[string]string{
		"Browser.setContextProxy":      `"host":"proxy.test"`,
		"Browser.setUserAgentOverride": `"userAgent":"UA/1"`,
		"Browser.setTimezoneOverride":  `"timezoneId":"Europe/Warsaw"`,
		"Browser.setLocaleOverride":    `"locale":"pl-PL"`,
		"Browser.setDefaultViewport":   `"viewportSize":{"height":740,"width":1366}`,
		"Browser.setInitScripts":       `"scripts":[{"script":"window.a=1"},{"script":"window.b=2"}]`,
	}
	for method, fragment := range want {
		calls := mb.CallsForMethod(method)
		if len(calls) != 1 || !strings.Contains(string(calls[0].Params), fragment) || !strings.Contains(string(calls[0].Params), `"browserContextId":"ctx-1"`) {
			t.Errorf("%s: calls %v, want one with %s for ctx-1", method, calls, fragment)
		}
	}
}

func TestCreateBrowserContextRemovesContextWhenIdentityFails(t *testing.T) {
	b, mb := newTestBridge()
	mb.SetResponse("", "Browser.createBrowserContext", json.RawMessage(`{"browserContextId":"ctx-1"}`), nil)
	mb.SetResponse("", "Browser.setInitScripts", nil, fmt.Errorf("boom"))

	_, cdpErr := b.handleTarget(nil, &cdp.Message{
		Method: "Target.createBrowserContext",
		Params: json.RawMessage(`{"initScripts":["window.a=1"]}`),
	})
	if cdpErr == nil {
		t.Fatal("context created although its identity could not be applied")
	}
	if len(mb.CallsForMethod("Browser.removeBrowserContext")) != 1 {
		t.Error("context was not removed")
	}
}
