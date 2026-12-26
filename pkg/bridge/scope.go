package bridge

import (
	"encoding/json"
	"strings"

	"github.com/VulpineOS/foxbridge/pkg/cdp"
)

// Context-scoped connections (ws path /devtools/context/<browserContextId>) are
// confined to one browser context: they only see its targets and events, and
// cannot reach browser-wide commands. This is what isolates sessions that share
// one browser process.

// scopedTargetMethods are the Target/Browser methods a scoped connection may
// call. Their handlers filter by the connection's context. Everything else in
// those domains acts browser-wide (other contexts, Browser.close) and is refused.
var scopedTargetMethods = map[string]bool{
	"Target.setDiscoverTargets":  true,
	"Target.setAutoAttach":       true,
	"Target.createTarget":        true,
	"Target.closeTarget":         true,
	"Target.getTargets":          true,
	"Target.getTargetInfo":       true,
	"Target.attachToTarget":      true,
	"Target.detachFromTarget":    true,
	"Target.activateTarget":      true,
	"Target.getBrowserContexts":  true,
	"Browser.getVersion":         true,
	"Browser.getWindowForTarget": true,
	"Browser.setWindowBounds":    true,
}

// checkScope rejects messages a context-scoped connection must not send.
func (b *Bridge) checkScope(conn *cdp.Connection, msg *cdp.Message) *cdp.Error {
	scope := conn.Scope()
	if scope == "" {
		return nil
	}
	if msg.SessionID != "" {
		// Unknown and foreign sessions look the same to the client.
		if info, ok := b.sessions.Get(msg.SessionID); !ok || info.BrowserContextID != scope {
			return &cdp.Error{Code: -32001, Message: "session not found"}
		}
	}
	browserWide := strings.HasPrefix(msg.Method, "Target.") || strings.HasPrefix(msg.Method, "Browser.")
	// Without a session, handlers fall back to the default context, so only the
	// scope-aware methods are allowed there.
	if (browserWide || msg.SessionID == "") && !scopedTargetMethods[msg.Method] {
		return &cdp.Error{Code: -32000, Message: msg.Method + " is not allowed on a context-scoped connection"}
	}
	return nil
}

// inScope reports whether a session is visible to the connection.
func inScope(conn *cdp.Connection, info *cdp.SessionInfo) bool {
	scope := conn.Scope()
	return scope == "" || info.BrowserContextID == scope
}

// pairAttachEvents builds the tab and page Target.attachedToTarget events for
// an existing target, as emitAutoAttachPair broadcasts them.
func pairAttachEvents(pair *targetPair) []*cdp.Message {
	url := pair.url
	if url == "" {
		url = "about:blank"
	}
	event := func(sessionID, targetID, targetType, targetURL string) *cdp.Message {
		params, _ := json.Marshal(map[string]interface{}{
			"sessionId": sessionID,
			"targetInfo": map[string]interface{}{
				"targetId":         targetID,
				"type":             targetType,
				"title":            "",
				"url":              targetURL,
				"attached":         true,
				"canAccessOpener":  false,
				"browserContextId": pair.browserCtxID,
			},
			"waitingForDebugger": true,
		})
		return &cdp.Message{Method: "Target.attachedToTarget", Params: params}
	}
	return []*cdp.Message{
		event(pair.tabSessionID, pair.tabTargetID, "tab", pair.url),
		event(pair.pageSessionID, pair.pageTargetID, "page", url),
	}
}
