package bridge

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/VulpineOS/foxbridge/pkg/cdp"
)

// contextProxyParams turns CDP's Target.createBrowserContext proxy fields into
// Juggler Browser.setContextProxy params. proxyServer is a URL such as
// "http://host:port"; as a Foxbridge extension it may carry credentials
// ("http://user:pass@host:port"), which Juggler answers proxy auth with.
// proxyBypassList is a comma-separated host list.
func contextProxyParams(proxyServer, bypassList string) (map[string]interface{}, *cdp.Error) {
	invalid := &cdp.Error{Code: -32602, Message: "invalid proxyServer: want scheme://[user:pass@]host:port"}
	u, err := url.Parse(proxyServer)
	if err != nil || u.Hostname() == "" {
		return nil, invalid
	}
	scheme := u.Scheme
	if scheme == "socks5" {
		scheme = "socks"
	}
	switch scheme {
	case "http", "https", "socks", "socks4":
	default:
		return nil, invalid
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		return nil, invalid
	}

	bypass := []string{}
	for _, host := range strings.Split(bypassList, ",") {
		if host = strings.TrimSpace(host); host != "" {
			bypass = append(bypass, host)
		}
	}
	params := map[string]interface{}{
		"type":   scheme,
		"host":   u.Hostname(),
		"port":   port,
		"bypass": bypass,
	}
	if u.User != nil {
		params["username"] = u.User.Username()
		if password, ok := u.User.Password(); ok {
			params["password"] = password
		}
	}
	return params, nil
}
