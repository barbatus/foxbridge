package bridge

// contextIdentity is a Foxbridge extension to Target.createBrowserContext: the
// per-context browser identity (as Camoufox's AsyncNewContext sets it), applied
// before any page of the context exists.
type contextIdentity struct {
	UserAgent  string `json:"userAgent"`
	Locale     string `json:"locale"`
	TimezoneID string `json:"timezoneId"`
	Viewport   *struct {
		Width             int     `json:"width"`
		Height            int     `json:"height"`
		DeviceScaleFactor float64 `json:"deviceScaleFactor"`
	} `json:"viewport"`
	// InitScripts run in every document of the context before page scripts.
	InitScripts []string `json:"initScripts"`
}

type jugglerCall struct {
	method string
	params map[string]interface{}
}

// calls returns the Juggler commands that apply the identity; the caller adds
// browserContextId to each.
func (id contextIdentity) calls() []jugglerCall {
	var calls []jugglerCall
	if id.UserAgent != "" {
		calls = append(calls, jugglerCall{"Browser.setUserAgentOverride", map[string]interface{}{"userAgent": id.UserAgent}})
	}
	if id.Locale != "" {
		calls = append(calls, jugglerCall{"Browser.setLocaleOverride", map[string]interface{}{"locale": id.Locale}})
	}
	if id.TimezoneID != "" {
		calls = append(calls, jugglerCall{"Browser.setTimezoneOverride", map[string]interface{}{"timezoneId": id.TimezoneID}})
	}
	if id.Viewport != nil {
		viewport := map[string]interface{}{
			"viewportSize": map[string]int{"width": id.Viewport.Width, "height": id.Viewport.Height},
		}
		if id.Viewport.DeviceScaleFactor > 0 {
			viewport["deviceScaleFactor"] = id.Viewport.DeviceScaleFactor
		}
		calls = append(calls, jugglerCall{"Browser.setDefaultViewport", map[string]interface{}{"viewport": viewport}})
	}
	if len(id.InitScripts) > 0 {
		scripts := make([]map[string]string, len(id.InitScripts))
		for i, script := range id.InitScripts {
			scripts[i] = map[string]string{"script": script}
		}
		calls = append(calls, jugglerCall{"Browser.setInitScripts", map[string]interface{}{"scripts": scripts}})
	}
	return calls
}
