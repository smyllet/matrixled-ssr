package main

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/smyllet/matrixled-ssr/renderer/internal/control"
	"github.com/smyllet/matrixled-ssr/renderer/internal/credential"
)

const (
	listenAddrEnv  = "RENDERER_LISTEN_ADDR"
	platformURLEnv = "RENDERER_PLATFORM_URL"
	tokenEnv       = "RENDERER_TOKEN"
	endpointsEnv   = "RENDERER_ENDPOINTS"
	stateFileEnv   = "RENDERER_STATE_FILE"

	defaultListenAddr = "127.0.0.1:8889"

	// The platform refuses a hello beyond these.
	maxEndpoints      = 4
	maxEndpointLength = 255
)

// config is the validated environment.
type config struct {
	listenAddr string
	controlURL string
	token      string
	// endpoints is empty when the address to declare is the listening one, whose
	// port is only known once it is open.
	endpoints []string
	stateFile string
}

// loadConfig never quotes the token in its errors, nor the platform URL, in which
// one could have been pasted.
func loadConfig(getenv func(string) string) (config, error) {
	c := config{listenAddr: getenv(listenAddrEnv), token: getenv(tokenEnv)}
	if c.listenAddr == "" {
		c.listenAddr = defaultListenAddr
	}
	var err error
	if c.controlURL, err = controlURL(getenv(platformURLEnv)); err != nil {
		return config{}, fmt.Errorf("%s: %w", platformURLEnv, err)
	}
	if err := checkToken(c.token); err != nil {
		return config{}, fmt.Errorf("%s: %w", tokenEnv, err)
	}
	if c.endpoints, err = parseEndpoints(getenv(endpointsEnv)); err != nil {
		return config{}, fmt.Errorf("%s: %w", endpointsEnv, err)
	}
	if len(c.endpoints) == 0 {
		host, _, err := net.SplitHostPort(c.listenAddr)
		if err != nil {
			return config{}, fmt.Errorf("%s: %w", listenAddrEnv, err)
		}
		if !concreteHost(host) {
			return config{}, fmt.Errorf("%s is required when %s (%s) names no host devices can connect to: set it to ws://<address of this machine>:<port>/",
				endpointsEnv, listenAddrEnv, c.listenAddr)
		}
	}
	if c.stateFile = getenv(stateFileEnv); c.stateFile == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return config{}, fmt.Errorf("%s is required, no default location: %w", stateFileEnv, err)
		}
		c.stateFile = filepath.Join(dir, "matrixled-renderer", "state.json")
	}
	return c, nil
}

func controlURL(base string) (string, error) {
	if base == "" {
		return "", errors.New("required, set it to the address of the platform")
	}
	u, err := url.Parse(base)
	if err != nil {
		return "", errors.New("not a URL")
	}
	switch u.Scheme {
	case "http", "https", "ws", "wss":
	default:
		return "", errors.New("must start with http://, https://, ws:// or wss://")
	}
	if u.Hostname() == "" {
		return "", errors.New("has no host")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("must have no credentials, query nor fragment")
	}
	return u.JoinPath(control.Path).String(), nil
}

func checkToken(token string) error {
	if token == "" {
		return errors.New("required, set it to the token of this renderer")
	}
	// Anything else could not travel in a header.
	printable := !strings.ContainsFunc(token, func(r rune) bool { return r <= ' ' || r > '~' })
	if _, ok := credential.Parse(token, credential.ScopeRenderer); !ok || !printable {
		return fmt.Errorf("not a renderer token, which looks like %s_<prefix>_<secret>", credential.ScopeRenderer)
	}
	return nil
}

func parseEndpoints(list string) ([]string, error) {
	if strings.TrimSpace(list) == "" {
		return nil, nil
	}
	endpoints := strings.Split(list, ",")
	if len(endpoints) > maxEndpoints {
		return nil, fmt.Errorf("%d addresses, at most %d", len(endpoints), maxEndpoints)
	}
	for i, endpoint := range endpoints {
		endpoint = strings.TrimSpace(endpoint)
		if len(endpoint) > maxEndpointLength {
			return nil, fmt.Errorf("address %d is longer than %d characters", i+1, maxEndpointLength)
		}
		u, err := url.Parse(endpoint)
		if err != nil || (u.Scheme != "ws" && u.Scheme != "wss") || u.Hostname() == "" {
			return nil, fmt.Errorf("address %d is not a ws:// or wss:// URL", i+1)
		}
		endpoints[i] = endpoint
	}
	return endpoints, nil
}

// concreteHost tells whether a listening host is also one to connect to.
func concreteHost(host string) bool {
	if host == "" {
		return false
	}
	address, err := netip.ParseAddr(host)
	return err != nil || !address.Unmap().IsUnspecified()
}

// listeningEndpoint keeps the configured host, and takes the port actually open.
func listeningEndpoint(listenAddr string, actual net.Addr) (string, error) {
	host, _, err := net.SplitHostPort(listenAddr)
	if err != nil {
		return "", err
	}
	_, port, err := net.SplitHostPort(actual.String())
	if err != nil {
		return "", err
	}
	return (&url.URL{Scheme: "ws", Host: net.JoinHostPort(host, port), Path: "/"}).String(), nil
}
