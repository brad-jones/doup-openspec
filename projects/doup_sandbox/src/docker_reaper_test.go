package src

import (
	"bufio"
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReaperFilterIsALabelQuery(t *testing.T) {
	filter := reaperFilter("abc123")
	require.True(t, strings.HasSuffix(filter, "\n"))
	query, err := url.ParseQuery(strings.TrimSuffix(filter, "\n"))
	require.NoError(t, err)
	assert.Equal(t, []string{SessionLabel + "=abc123"}, query["label"])
}

func TestReaperHandshake(t *testing.T) {
	for name, answer := range map[string]string{"acked": "ACK\n", "refused": "NOPE\n", "hung up": ""} {
		t.Run(name, func(t *testing.T) {
			client, server := net.Pipe()
			defer func() { _ = client.Close() }()
			// net.Pipe fails SetDeadline once the far end is closed, so the server end must outlive the handshake
			// (except when the test is simulating a hang up).
			defer func() { _ = server.Close() }()
			received := make(chan string, 1)
			go func() {
				line, _ := bufio.NewReader(server).ReadString('\n')
				received <- line
				if answer == "" {
					_ = server.Close()
					return
				}
				_, _ = server.Write([]byte(answer))
			}()
			err := reaperHandshake(t.Context(), client, "label=x\n")
			assert.Equal(t, "label=x\n", <-received)
			if answer == "ACK\n" {
				assert.NoError(t, err)
			} else {
				assert.Error(t, err)
			}
		})
	}
}

func TestReaperSocket(t *testing.T) {
	assert.Equal(t, "/var/run/docker.sock", reaperSocket("unix:///Users/me/.docker/run/docker.sock", "Docker Desktop"))
	assert.Equal(t, "/run/user/1000/docker.sock", reaperSocket("unix:///run/user/1000/docker.sock", "Ubuntu 24.04"))
	assert.Equal(t, "/var/run/docker.sock", reaperSocket("tcp://remote:2375", "Ubuntu 24.04"))
}

func TestReaperAddress(t *testing.T) {
	local, err := reaperAddress("unix:///var/run/docker.sock")
	require.NoError(t, err)
	assert.Equal(t, address{bind: netip.MustParseAddr("127.0.0.1"), dial: "127.0.0.1"}, local)

	remote, err := reaperAddress("tcp://build-box:2376")
	require.NoError(t, err)
	assert.Equal(t, address{dial: "build-box"}, remote)

	_, err = reaperAddress("ssh://me@build-box")
	assert.Error(t, err)
}

// Scenario: "Reaper can't start".
func TestAReaperThatCantStartOnlyWarns(t *testing.T) {
	var logs syncBuffer
	engine := fakeDaemon(t, DockerOptions{Logger: slog.New(slog.NewTextHandler(&logs, nil))},
		func(w http.ResponseWriter, r *http.Request, path string) {
			switch {
			case strings.HasPrefix(path, "/images/"):
				_, _ = w.Write([]byte(`{}`))
			case path == "/info":
				_, _ = w.Write([]byte(`{"OperatingSystem":"Ubuntu"}`))
			case path == "/containers/create":
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"message":"no reapers here"}`))
			default:
				notFound(w)
			}
		})

	err := engine.waitCleanup(t.Context())
	require.ErrorContains(t, err, "no reapers here")
	assert.Contains(t, logs.String(), "level=WARN")
	assert.Contains(t, logs.String(), "no reapers here")
}

func TestADisabledReaperIsNeverStarted(t *testing.T) {
	engine := fakeDaemon(t, DockerOptions{Reaper: ReaperOptions{Disabled: true}},
		func(w http.ResponseWriter, _ *http.Request, path string) {
			t.Errorf("unexpected request for %s", path)
			notFound(w)
		})
	engine.startReaper()
	assert.NoError(t, engine.waitCleanup(context.Background()))
}
