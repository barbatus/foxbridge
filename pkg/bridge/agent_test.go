package bridge

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/VulpineOS/foxbridge/pkg/cdp"
)

func TestFoxbridgeSnapshotAndClick(t *testing.T) {
	b, mb := newTestBridge()
	b.sessions.Add(&cdp.SessionInfo{SessionID: "s1", JugglerSessionID: "j1", TargetID: "t1", Type: "page"})
	mb.SetResponse("j1", "Runtime.evaluate", json.RawMessage(`{"result":{"type":"object","value":{
		"url":"https://example.com/","title":"Example","viewport":{"width":800,"height":600},"scrollX":0,"scrollY":120,
		"elements":[{"tag":"a","name":"More","x":10,"y":20,"width":50,"height":10,"path":"html>body:nth-of-type(1)>a:nth-of-type(1)"}]}}}`), nil)
	mb.SetResponse("j1", "Page.screenshot", json.RawMessage(`{"data":"aW1n"}`), nil)

	result, cdpErr := b.handleFoxbridge(nil, &cdp.Message{SessionID: "s1", Method: "Foxbridge.getSnapshot", Params: json.RawMessage(`{"screenshot":true}`)})
	if cdpErr != nil {
		t.Fatal(cdpErr.Message)
	}
	var snap snapshot
	json.Unmarshal(result, &snap)
	if len(snap.Elements) != 1 || snap.Elements[0].Ref != 1 || snap.Elements[0].Path != "" || snap.Screenshot != "aW1n" {
		t.Fatalf("unexpected snapshot: %s", result)
	}
	shots := mb.CallsForMethod("Page.screenshot")
	if len(shots) != 1 || !strings.Contains(string(shots[0].Params), `"y":120`) {
		t.Errorf("screenshot not clipped to the scrolled viewport: %+v", shots)
	}

	// Click by ref resolves the stored path, then moves, presses, releases.
	mb.SetResponse("j1", "Runtime.evaluate", json.RawMessage(`{"result":{"type":"object","value":{"x":35,"y":25}}}`), nil)
	if _, cdpErr := b.handleFoxbridge(nil, &cdp.Message{SessionID: "s1", Method: "Foxbridge.click", Params: json.RawMessage(`{"ref":1}`)}); cdpErr != nil {
		t.Fatal(cdpErr.Message)
	}
	mouse := mb.CallsForMethod("Page.dispatchMouseEvent")
	if len(mouse) != 3 || !strings.Contains(string(mouse[1].Params), `"x":35`) {
		t.Errorf("click sent %d mouse events: %+v", len(mouse), mouse)
	}

	if _, cdpErr := b.handleFoxbridge(nil, &cdp.Message{SessionID: "s1", Method: "Foxbridge.click", Params: json.RawMessage(`{"ref":2}`)}); cdpErr == nil {
		t.Error("click on an unknown ref succeeded")
	}
	if _, cdpErr := b.handleFoxbridge(nil, &cdp.Message{SessionID: "s1", Method: "Foxbridge.click", Params: json.RawMessage(`{"x":5,"y":6}`)}); cdpErr != nil {
		t.Errorf("click by coordinates failed: %s", cdpErr.Message)
	}
}

func TestEvalValueRetriesLostContext(t *testing.T) {
	b, mb := newTestBridge()
	b.sessions.Add(&cdp.SessionInfo{SessionID: "s1", JugglerSessionID: "j1", TargetID: "t1", Type: "page"})
	lost := fmt.Errorf("Failed to find execution context with id = id-8")
	mb.SetResponse("j1", "Runtime.evaluate", nil, lost)
	go func() {
		time.Sleep(3 * contextRetryDelay)
		mb.SetResponse("j1", "Runtime.evaluate", json.RawMessage(`{"result":{"type":"number","value":42}}`), nil)
	}()
	var got int
	if cdpErr := b.evalValue(nil, "s1", "42", &got); cdpErr != nil || got != 42 {
		t.Fatalf("got %d, err %v", got, cdpErr)
	}
	if n := len(mb.CallsForMethod("Runtime.evaluate")); n < 2 {
		t.Errorf("evaluate called %d times, want a retry", n)
	}
}
