package bridge

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/VulpineOS/foxbridge/pkg/cdp"
)

// Foxbridge.* — non-standard commands for AI agents and remote-control UIs:
//
//	Foxbridge.getSnapshot {screenshot?, format?, quality?}
//	  → {url, title, viewport, scrollX, scrollY, elements: [{ref, tag, role, type, name, x, y, width, height}], screenshot?}
//	Foxbridge.click {ref} | {x, y}  [button, clickCount]
//	  → {x, y}
//
// Element coordinates and click coordinates are CSS pixels relative to the
// viewport, the same space as the screenshot.

// Page scripts, kept as .js files so they can be edited and linted as JavaScript.
var (
	//go:embed js/snapshot.js
	snapshotJS string
	//go:embed js/locate.js
	locateJS string
)

type snapshotElement struct {
	Ref    int     `json:"ref"`
	Tag    string  `json:"tag"`
	Role   string  `json:"role,omitempty"`
	Type   string  `json:"type,omitempty"`
	Name   string  `json:"name"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Path   string  `json:"path,omitempty"`
}

type snapshot struct {
	URL      string `json:"url"`
	Title    string `json:"title"`
	Viewport struct {
		Width  float64 `json:"width"`
		Height float64 `json:"height"`
	} `json:"viewport"`
	ScrollX    float64           `json:"scrollX"`
	ScrollY    float64           `json:"scrollY"`
	Elements   []snapshotElement `json:"elements"`
	Screenshot string            `json:"screenshot,omitempty"`
}

func (b *Bridge) handleFoxbridge(conn *cdp.Connection, msg *cdp.Message) (json.RawMessage, *cdp.Error) {
	switch msg.Method {
	case "Foxbridge.getSnapshot":
		var params struct {
			Screenshot bool   `json:"screenshot"`
			Format     string `json:"format"`
			Quality    int    `json:"quality"`
		}
		if msg.Params != nil {
			json.Unmarshal(msg.Params, &params)
		}

		var snap snapshot
		if cdpErr := b.evalValue(conn, msg.SessionID, snapshotJS, &snap); cdpErr != nil {
			return nil, cdpErr
		}
		paths := make([]string, len(snap.Elements))
		for i := range snap.Elements {
			paths[i] = snap.Elements[i].Path
			snap.Elements[i].Path = ""
			snap.Elements[i].Ref = i + 1
		}
		b.snapshotRefsMu.Lock()
		b.snapshotRefs[msg.SessionID] = paths
		b.snapshotRefsMu.Unlock()

		if params.Screenshot {
			format := params.Format
			if format == "" {
				format = "jpeg"
			}
			// Juggler clips in document coordinates; clip to the viewport so the
			// image lines up with the element coordinates.
			shot, cdpErr := b.handlePage(conn, &cdp.Message{
				SessionID: msg.SessionID,
				Method:    "Page.captureScreenshot",
				Params: mustMarshal(map[string]interface{}{
					"format":  format,
					"quality": params.Quality,
					"clip": map[string]float64{
						"x": snap.ScrollX, "y": snap.ScrollY,
						"width": snap.Viewport.Width, "height": snap.Viewport.Height,
					},
				}),
			})
			if cdpErr != nil {
				return nil, cdpErr
			}
			var data struct {
				Data string `json:"data"`
			}
			json.Unmarshal(shot, &data)
			snap.Screenshot = data.Data
		}
		return marshalResult(snap)

	case "Foxbridge.click":
		var params struct {
			Ref        *int     `json:"ref"`
			X          *float64 `json:"x"`
			Y          *float64 `json:"y"`
			Button     string   `json:"button"`
			ClickCount int      `json:"clickCount"`
		}
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			return nil, &cdp.Error{Code: -32602, Message: "invalid params"}
		}
		var point struct {
			X float64 `json:"x"`
			Y float64 `json:"y"`
		}
		switch {
		case params.Ref != nil:
			b.snapshotRefsMu.Lock()
			paths := b.snapshotRefs[msg.SessionID]
			b.snapshotRefsMu.Unlock()
			if *params.Ref < 1 || *params.Ref > len(paths) {
				return nil, &cdp.Error{Code: -32602, Message: fmt.Sprintf("unknown ref %d: take a new snapshot", *params.Ref)}
			}
			// shortcut: the path is re-resolved, not pinned to the node, so after
			// a DOM change it can hit a sibling; hold object handles if that bites.
			var found *struct {
				X float64 `json:"x"`
				Y float64 `json:"y"`
			}
			js := strings.Replace(locateJS, "__PATH__", toJSString(paths[*params.Ref-1]), 1)
			if cdpErr := b.evalValue(conn, msg.SessionID, js, &found); cdpErr != nil {
				return nil, cdpErr
			}
			if found == nil {
				return nil, &cdp.Error{Code: -32000, Message: fmt.Sprintf("ref %d is no longer on the page: take a new snapshot", *params.Ref)}
			}
			point = *found
		case params.X != nil && params.Y != nil:
			point.X, point.Y = *params.X, *params.Y
		default:
			return nil, &cdp.Error{Code: -32602, Message: "ref or x and y required"}
		}

		button := params.Button
		if button == "" {
			button = "left"
		}
		clickCount := params.ClickCount
		if clickCount == 0 {
			clickCount = 1
		}
		for _, eventType := range []string{"mouseMoved", "mousePressed", "mouseReleased"} {
			event := map[string]interface{}{"type": eventType, "x": point.X, "y": point.Y, "button": button}
			if eventType != "mouseMoved" {
				event["clickCount"] = clickCount
			}
			if _, cdpErr := b.handleInput(conn, &cdp.Message{
				SessionID: msg.SessionID,
				Method:    "Input.dispatchMouseEvent",
				Params:    mustMarshal(event),
			}); cdpErr != nil {
				return nil, cdpErr
			}
		}
		return marshalResult(point)

	default:
		return nil, &cdp.Error{Code: -32601, Message: fmt.Sprintf("method not found: %s", msg.Method)}
	}
}

// evalValue evaluates an expression in the page and decodes its value into out.
// A page that navigates or reloads destroys its execution context; evaluating
// in it fails until the new one is reported. These bound the wait for it.
const (
	contextRetries    = 25
	contextRetryDelay = 200 * time.Millisecond
)

func (b *Bridge) evalValue(conn *cdp.Connection, sessionID, expression string, out interface{}) *cdp.Error {
	var raw json.RawMessage
	var cdpErr *cdp.Error
	for attempt := 0; ; attempt++ {
		raw, cdpErr = b.handleRuntime(conn, &cdp.Message{
			SessionID: sessionID,
			Method:    "Runtime.evaluate",
			Params:    mustMarshal(map[string]interface{}{"expression": expression, "returnByValue": true}),
		})
		if cdpErr == nil || attempt == contextRetries || !isLostContext(cdpErr.Message) {
			break
		}
		time.Sleep(contextRetryDelay)
	}
	if cdpErr != nil {
		return cdpErr
	}
	var res struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails json.RawMessage `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return &cdp.Error{Code: -32000, Message: err.Error()}
	}
	if len(res.ExceptionDetails) > 0 {
		return &cdp.Error{Code: -32000, Message: "page script failed: " + string(res.ExceptionDetails)}
	}
	if len(res.Result.Value) == 0 {
		return nil // undefined/null: leave out at its zero value
	}
	if err := json.Unmarshal(res.Result.Value, out); err != nil {
		return &cdp.Error{Code: -32000, Message: err.Error()}
	}
	return nil
}

func isLostContext(message string) bool {
	return strings.Contains(message, "execution context") || strings.Contains(message, "Execution context was destroyed")
}
