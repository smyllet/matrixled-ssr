package main

import (
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const testToken = "mxr_0123456789ab_verysecret"

func environment(changes map[string]string) func(string) string {
	values := map[string]string{
		platformURLEnv: "https://platform.example.com",
		tokenEnv:       testToken,
	}
	for name, value := range changes {
		values[name] = value
	}
	return func(name string) string { return values[name] }
}

func TestLoadConfig(t *testing.T) {
	for base, want := range map[string]string{
		"https://platform.example.com":       "https://platform.example.com/api/v1/renderer/control",
		"http://localhost:3333/":             "http://localhost:3333/api/v1/renderer/control",
		"wss://platform.example.com/matrix/": "wss://platform.example.com/matrix/api/v1/renderer/control",
		"ws://[::1]:3333":                    "ws://[::1]:3333/api/v1/renderer/control",
	} {
		t.Run("the control path is appended to "+base, func(t *testing.T) {
			c, err := loadConfig(environment(map[string]string{platformURLEnv: base}))
			if err != nil || c.controlURL != want {
				t.Errorf("URL = %q, %v, want %q", c.controlURL, err, want)
			}
		})
	}

	t.Run("the endpoints are a list", func(t *testing.T) {
		c, err := loadConfig(environment(map[string]string{
			listenAddrEnv: "0.0.0.0:8889",
			endpointsEnv:  "wss://renderer.lan:8889, ws://192.168.1.50:8889/",
		}))
		if want := []string{"wss://renderer.lan:8889", "ws://192.168.1.50:8889/"}; err != nil || !slices.Equal(c.endpoints, want) {
			t.Errorf("endpoints = %q, %v", c.endpoints, err)
		}
	})

	long := "ws://" + strings.Repeat("a", 251)
	for _, test := range []struct{ name, variable, value, blames string }{
		{"no platform", platformURLEnv, "", platformURLEnv},
		{"a platform without a scheme", platformURLEnv, "localhost:3333", platformURLEnv},
		{"another scheme", platformURLEnv, "ftp://platform", platformURLEnv},
		{"no host", platformURLEnv, "http://:3333", platformURLEnv},
		{"a password in the URL", platformURLEnv, "https://user:verysecret@platform", platformURLEnv},
		{"a token in the URL", platformURLEnv, "https://platform?token=verysecret", platformURLEnv},
		{"an invalid URL", platformURLEnv, "https://verysecret:x", platformURLEnv},
		{"no token", tokenEnv, "", tokenEnv},
		{"a device token", tokenEnv, "mxd_0123456789ab_verysecret", tokenEnv},
		{"a token with a line break", tokenEnv, testToken + "\n", tokenEnv},
		{"an http endpoint", endpointsEnv, "http://renderer.lan", endpointsEnv},
		{"an empty endpoint", endpointsEnv, "ws://a,", endpointsEnv},
		{"five endpoints", endpointsEnv, "ws://a,ws://b,ws://c,ws://d,ws://e", endpointsEnv},
		{"an endpoint of 256 characters", endpointsEnv, long, endpointsEnv},
		{"a listening address without a port", listenAddrEnv, "localhost", listenAddrEnv},
		{"0.0.0.0 without endpoints", listenAddrEnv, "0.0.0.0:8889", endpointsEnv + " is required"},
		{"every interface without endpoints", listenAddrEnv, ":8889", endpointsEnv + " is required"},
		{"[::] without endpoints", listenAddrEnv, "[::]:8889", endpointsEnv + " is required"},
	} {
		t.Run(test.name+" is refused", func(t *testing.T) {
			_, err := loadConfig(environment(map[string]string{test.variable: test.value}))
			if err == nil || !strings.Contains(err.Error(), test.blames) {
				t.Fatalf("error = %v, want one naming %s", err, test.blames)
			}
			if strings.Contains(err.Error(), "verysecret") {
				t.Errorf("the error quotes a secret: %v", err)
			}
		})
	}
}

func TestStateFile(t *testing.T) {
	t.Run("the variable names it", func(t *testing.T) {
		c, err := loadConfig(environment(map[string]string{stateFileEnv: "/data/state.json"}))
		if err != nil || c.stateFile != "/data/state.json" {
			t.Errorf("file = %q, %v", c.stateFile, err)
		}
	})
	t.Run("by default, it goes with the configuration of the user", func(t *testing.T) {
		dir, err := os.UserConfigDir()
		if err != nil {
			t.Skip(err)
		}
		c, err := loadConfig(environment(nil))
		if want := filepath.Join(dir, "matrixled-renderer", "state.json"); err != nil || c.stateFile != want {
			t.Errorf("file = %q, %v, want %q", c.stateFile, err, want)
		}
	})
	t.Run("without a home directory, the variable is required", func(t *testing.T) {
		t.Setenv("HOME", "")
		t.Setenv("XDG_CONFIG_HOME", "")
		if _, err := loadConfig(environment(nil)); err == nil || !strings.Contains(err.Error(), stateFileEnv) {
			t.Errorf("error = %v", err)
		}
	})
}

func TestListeningEndpoint(t *testing.T) {
	actual := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 4321}
	for listen, want := range map[string]string{
		"127.0.0.1:0":    "ws://127.0.0.1:4321/",
		"localhost:4321": "ws://localhost:4321/",
		"[::1]:4321":     "ws://[::1]:4321/",
	} {
		if got, err := listeningEndpoint(listen, actual); err != nil || got != want {
			t.Errorf("%s declares %q, %v, want %q", listen, got, err, want)
		}
	}
}
