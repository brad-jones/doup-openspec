package src

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pullDaemon is a Docker strategy whose daemon has no images until they're pulled, & records the X-Registry-Auth of
// every pull. A pull streams lines, then waits for release (when given), & succeeds unless the stream failed it.
func pullDaemon(t *testing.T, release <-chan struct{}, lines ...string) (*dockerStrategy, *pulls) {
	t.Helper()
	return pullDaemonWith(t, DockerOptions{}, release, lines...)
}

func pullDaemonWith(
	t *testing.T,
	options DockerOptions,
	release <-chan struct{},
	lines ...string,
) (*dockerStrategy, *pulls) {
	t.Helper()
	recorded := &pulls{present: map[string]bool{}, started: make(chan struct{}, 16)}
	if len(lines) == 0 {
		lines = []string{`{"status":"Downloaded newer image"}`}
	}
	options.Reaper = ReaperOptions{Disabled: true}
	engine := fakeDaemon(t, options, func(w http.ResponseWriter, r *http.Request, path string) {
		switch {
		case strings.HasPrefix(path, "/images/") && strings.HasSuffix(path, "/json"):
			recorded.inspects.Add(1)
			name := strings.TrimSuffix(strings.TrimPrefix(path, "/images/"), "/json")
			if recorded.inspectStatus != 0 {
				w.WriteHeader(recorded.inspectStatus)
				_, _ = w.Write([]byte(`{"message":"daemon exploded with password=hunter2"}`))
				return
			}
			if recorded.has(name) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"Id":"sha256:` + strings.Repeat("b", 64) + `"}`))
				return
			}
			notFound(w)
		case path == "/images/create":
			image := r.URL.Query().Get("fromImage")
			recorded.add(image, r.Header.Get("X-Registry-Auth"))
			recorded.started <- struct{}{}
			if recorded.createStatus != 0 {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(recorded.createStatus)
				_, _ = w.Write([]byte(`{"message":"refused for token=abc123"}`))
				return
			}
			for _, line := range lines {
				_, _ = w.Write([]byte(line + "\n"))
				if f, ok := w.(http.Flusher); ok {
					f.Flush()
				}
			}
			if release != nil {
				select {
				case <-release:
				case <-r.Context().Done():
					return
				}
			}
			if !strings.Contains(strings.Join(lines, ""), `"errorDetail"`) {
				recorded.markPresent(image)
			}
		default:
			notFound(w)
		}
	})
	return engine, recorded
}

type pulls struct {
	mu       sync.Mutex
	images   []string
	auths    []string
	present  map[string]bool
	inspects atomic.Int32
	// started is sent to for every pull requested.
	started chan struct{}
	// inspectStatus & createStatus, when set before the first call, fail the inspection or the pull request.
	inspectStatus, createStatus int
}

func (p *pulls) add(image, auth string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.images = append(p.images, image)
	p.auths = append(p.auths, auth)
}

func (p *pulls) snapshot() ([]string, []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.images...), append([]string(nil), p.auths...)
}

func (p *pulls) markPresent(image string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.present[image] = true
}

// has is whether a pull of the image (given as the daemon's inspect path names it, with its tag or digest) succeeded.
func (p *pulls) has(name string) bool {
	if i := strings.Index(name, "@"); i >= 0 {
		name = name[:i]
	} else if i := strings.LastIndex(name, ":"); i > strings.LastIndex(name, "/") {
		name = name[:i]
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.present[name]
}

// pullLog records a listener's events.
type pullLog struct {
	mu     sync.Mutex
	events []PullEvent
}

func (l *pullLog) record(e PullEvent) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.events = append(l.events, e)
}

// lines is the events as short strings, eg: `progress 1 5/10`, `done 1 10/10`.
func (l *pullLog) lines() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := []string{}
	for _, e := range l.events {
		switch e.Kind {
		case PullStarted:
			out = append(out, "start")
		case PullProgress:
			out = append(out, fmt.Sprintf("progress %s %d/%d", e.Part, e.Done, e.Total))
		case PullPartDone:
			out = append(out, fmt.Sprintf("done %s %d/%d", e.Part, e.Done, e.Total))
		case PullEnded:
			if e.Err != nil {
				out = append(out, "end failed")
			} else {
				out = append(out, "end ok")
			}
		}
	}
	return out
}

func (l *pullLog) last() PullEvent {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.events[len(l.events)-1]
}

func TestPullsUseTheDockerConfigsCredentials(t *testing.T) {
	credentials := base64.StdEncoding.EncodeToString([]byte("robot:s3cret"))
	dockerConfig(t, `{"auths":{"registry.example.com":{"auth":"`+credentials+`"}}}`, nil)
	engine, recorded := pullDaemon(t, nil)

	require.NoError(t, engine.ensureImage(t.Context(), "registry.example.com/team/app:1"))
	require.NoError(t, engine.ensureImage(t.Context(), "docker.io/library/busybox:stable"))

	images, auths := recorded.snapshot()
	assert.Equal(t, []string{"registry.example.com/team/app", "docker.io/library/busybox"}, images)
	decoded, err := base64.URLEncoding.DecodeString(auths[0])
	require.NoError(t, err)
	var auth struct{ Username, Password, ServerAddress string }
	require.NoError(t, json.Unmarshal(decoded, &auth))
	assert.Equal(t, "robot", auth.Username)
	assert.Equal(t, "s3cret", auth.Password)
	assert.Equal(t, "registry.example.com", auth.ServerAddress)
	assert.Empty(t, auths[1], "no credentials for docker.io, so pulled anonymously")
}

// Scenario: "Concurrent pulls of one image" & "One progress stream for concurrent pulls".
func TestConcurrentPullsOfAnImageAreShared(t *testing.T) {
	dockerConfig(t, `{}`, nil)
	release := make(chan struct{})
	log := &pullLog{}
	engine, recorded := pullDaemonWith(t, DockerOptions{PullProgress: log.record}, release)

	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			assert.NoError(t, engine.ensureImage(t.Context(), "busybox:stable"))
		})
	}
	<-recorded.started
	close(release)
	wg.Wait()

	images, _ := recorded.snapshot()
	assert.Len(t, images, 1)
	assert.Equal(t, []string{"start", "end ok"}, log.lines())
}

// Scenario: "Image already present" & "Local identity".
func TestAnImageThatIsPresentIsNotReported(t *testing.T) {
	dockerConfig(t, `{}`, nil)
	log := &pullLog{}
	engine, recorded := pullDaemonWith(t, DockerOptions{PullProgress: log.record}, nil)
	recorded.markPresent("busybox")

	require.NoError(t, engine.ensureImage(t.Context(), "busybox:stable"))

	images, _ := recorded.snapshot()
	assert.Empty(t, images)
	assert.Empty(t, log.lines())
}

// Scenario: "Inspection fails".
func TestAFailedInspectionIsNotPulledOrReported(t *testing.T) {
	dockerConfig(t, `{}`, nil)
	log := &pullLog{}
	engine, recorded := pullDaemonWith(t, DockerOptions{PullProgress: log.record}, nil)
	recorded.inspectStatus = http.StatusInternalServerError

	err := engine.ensureImage(t.Context(), "busybox:stable")

	var pullErr *ImagePullError
	require.ErrorAs(t, err, &pullErr)
	assert.Equal(t, errInspectionFailed, pullErr.SafeCause())
	images, _ := recorded.snapshot()
	assert.Empty(t, images)
	assert.Empty(t, log.lines())
}

func TestACancelledCallerDoesNotJoinAPull(t *testing.T) {
	dockerConfig(t, `{}`, nil)
	engine, recorded := pullDaemon(t, nil)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	require.ErrorIs(t, engine.ensureImage(ctx, "busybox:stable"), context.Canceled)
	assert.Zero(t, recorded.inspects.Load())
}

// Scenario: "A caller gives up".
func TestAPullCarriesOnWhenACallerGivesUp(t *testing.T) {
	dockerConfig(t, `{}`, nil)
	release := make(chan struct{})
	log := &pullLog{}
	engine, recorded := pullDaemonWith(t, DockerOptions{PullProgress: log.record}, release)
	ctx, cancel := context.WithCancel(t.Context())

	gaveUp := make(chan error, 1)
	go func() { gaveUp <- engine.ensureImage(ctx, "busybox:stable") }()
	other := make(chan error, 1)
	go func() { other <- engine.ensureImage(t.Context(), "busybox:stable") }()
	<-recorded.started
	cancel()
	require.ErrorIs(t, <-gaveUp, context.Canceled)
	close(release)

	require.NoError(t, <-other)
	assert.Equal(t, []string{"start", "end ok"}, log.lines())
}

// Scenario: "Image pulled" & "Mixed parts".
func TestAPullReportsItsDownloadedParts(t *testing.T) {
	dockerConfig(t, `{}`, nil)
	log := &pullLog{}
	engine, _ := pullDaemonWith(t, DockerOptions{PullProgress: log.record}, nil,
		`{"status":"Pulling fs layer","id":"aaa"}`,
		`{"status":"Pulling fs layer","id":"bbb"}`,
		`{"status":"Pulling fs layer","id":"ccc"}`,
		`{"status":"Waiting","id":"bbb"}`,
		`{"status":"Already exists","id":"aaa"}`,
		`{"status":"Downloading","id":"bbb","progressDetail":{"current":5,"total":10}}`,
		`{"status":"Downloading","id":"bbb","progressDetail":{"current":10,"total":10}}`,
		`{"status":"Download complete","id":"bbb"}`,
		`{"status":"Extracting","id":"bbb","progressDetail":{"current":3,"total":10}}`,
		`{"status":"Pull complete","id":"bbb"}`,
		`{"status":"Pull complete","id":"ccc"}`,
		`{"status":"Digest: sha256:abc"}`,
		`{"status":"Downloaded newer image for busybox:stable"}`,
	)

	require.NoError(t, engine.ensureImage(t.Context(), "busybox:stable"))

	assert.Equal(t, []string{
		"start", "progress 1 5/10", "progress 1 10/10", "done 1 10/10", "done 2 0/0", "end ok",
	}, log.lines())
}

// Scenario: "No separate completion".
func TestAPartWithoutACompletionCompletesWhenThePullEnds(t *testing.T) {
	dockerConfig(t, `{}`, nil)
	log := &pullLog{}
	engine, _ := pullDaemonWith(t, DockerOptions{PullProgress: log.record}, nil,
		`{"status":"Downloading","id":"aaa","progressDetail":{"current":8,"total":10}}`,
		`{"status":"Downloading","id":"bbb","progressDetail":{"current":4}}`,
	)

	require.NoError(t, engine.ensureImage(t.Context(), "busybox:stable"))

	assert.Equal(t, []string{
		"start", "progress 1 8/10", "progress 2 4/0", "done 1 10/10", "done 2 4/0", "end ok",
	}, log.lines())
}

// Scenario: "Pull fails part way", with the stream's classification kept & no raw text in the safe cause.
func TestAPullFailingPartWayIsAnImagePullError(t *testing.T) {
	cases := map[string]struct {
		message string
		want    error
		class   error
	}{
		"unauthorized": {
			`{"errorDetail":{"code":401,"message":"bad password=hunter2"}}`,
			errPullDenied,
			cerrdefs.ErrUnauthenticated,
		},
		"forbidden": {
			`{"errorDetail":{"code":403,"message":"bad password=hunter2"}}`,
			errPullDenied,
			cerrdefs.ErrPermissionDenied,
		},
		"not found": {
			`{"errorDetail":{"code":404,"message":"bad password=hunter2"}}`,
			errPullNotFound,
			cerrdefs.ErrNotFound,
		},
		"unknown 4xx": {
			`{"errorDetail":{"code":418,"message":"bad password=hunter2"}}`,
			errPullFailed,
			cerrdefs.ErrInvalidArgument,
		},
		"uncoded": {`{"errorDetail":{"message":"bad password=hunter2"}}`, errPullFailed, nil},
	}
	for name, tc := range cases {
		for _, listening := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s listening=%t", name, listening), func(t *testing.T) {
				dockerConfig(t, `{}`, nil)
				log := &pullLog{}
				options := DockerOptions{}
				if listening {
					options.PullProgress = log.record
				}
				engine, _ := pullDaemonWith(t, options, nil,
					`{"status":"Downloading","id":"aaa","progressDetail":{"current":8,"total":10}}`, tc.message)

				err := engine.ensureImage(t.Context(), "busybox:nope")

				var pullErr *ImagePullError
				require.ErrorAs(t, err, &pullErr)
				assert.Equal(t, "busybox:nope", pullErr.Image)
				assert.ErrorContains(t, err, "bad password=hunter2")
				assert.Equal(t, tc.want, pullErr.SafeCause())
				if tc.class != nil {
					assert.ErrorIs(t, err, tc.class)
				}
				assert.False(t, cerrdefs.IsNotFound(err) && tc.class != cerrdefs.ErrNotFound)
				if listening {
					assert.Equal(t, []string{"start", "progress 1 8/10", "end failed"}, log.lines())
					assert.Same(t, pullErr, log.last().Err)
				}
			})
		}
	}
}

// Scenario: "Pull fails before it starts".
func TestAPullRefusedBeforeItStartsIsReported(t *testing.T) {
	dockerConfig(t, `{}`, nil)
	log := &pullLog{}
	engine, recorded := pullDaemonWith(t, DockerOptions{PullProgress: log.record}, nil)
	recorded.createStatus = http.StatusNotFound

	err := engine.ensureImage(t.Context(), "busybox:nope")

	var pullErr *ImagePullError
	require.ErrorAs(t, err, &pullErr)
	assert.Equal(t, errPullNotFound, pullErr.SafeCause())
	assert.Equal(t, []string{"start", "end failed"}, log.lines())
}

func TestAMalformedStreamFailsTheWholePull(t *testing.T) {
	dockerConfig(t, `{}`, nil)
	log := &pullLog{}
	engine, _ := pullDaemonWith(t, DockerOptions{PullProgress: log.record}, nil,
		`{"status":"Downloading","id":"aaa","progressDetail":{"current":8,"total":10}}`, `{not json`)

	var pullErr *ImagePullError
	require.ErrorAs(t, engine.ensureImage(t.Context(), "busybox:stable"), &pullErr)

	assert.Equal(t, errPullFailed, pullErr.SafeCause())
	assert.Equal(t, []string{"start", "progress 1 8/10", "end failed"}, log.lines())
}

func TestACancelledStreamEndsThePullAsCancelled(t *testing.T) {
	dockerConfig(t, `{}`, nil)
	log := &pullLog{}
	release := make(chan struct{})
	engine, recorded := pullDaemonWith(t, DockerOptions{PullProgress: log.record}, release,
		`{"status":"Downloading","id":"aaa","progressDetail":{"current":8,"total":10}}`)

	failed := make(chan error, 1)
	go func() { failed <- engine.ensureImage(t.Context(), "busybox:stable") }()
	<-recorded.started
	require.Eventually(t, func() bool { return len(log.lines()) == 2 }, 5*time.Second, time.Millisecond)
	engine.cancel()

	var pullErr *ImagePullError
	require.ErrorAs(t, <-failed, &pullErr)
	assert.Equal(t, context.Canceled, pullErr.SafeCause())
	assert.Equal(t, []string{"start", "progress 1 8/10", "end failed"}, log.lines())
}

func TestSafeCauseNeverKeepsRawDiagnostics(t *testing.T) {
	raw := errors.New("password=hunter2")
	cases := map[string]struct {
		err  error
		want error
	}{
		"local image missing":  {errLocalImageMissing, errLocalImageMissing},
		"cancelled":            {fmt.Errorf("x: %w", context.Canceled), context.Canceled},
		"deadline":             {fmt.Errorf("x: %w", context.DeadlineExceeded), context.DeadlineExceeded},
		"inspection":           {&inspectError{raw}, errInspectionFailed},
		"inspection cancelled": {&inspectError{context.Canceled}, context.Canceled},
		"unclassified":         {raw, errPullFailed},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			cause := (&ImagePullError{Image: "busybox", Err: tc.err}).SafeCause()
			assert.Equal(t, tc.want, cause)
			assert.NotContains(t, cause.Error(), "hunter2")
		})
	}
}

// Scenario: "Missing image".
func TestAFailedPullIsAnImagePullError(t *testing.T) {
	dockerConfig(t, `{}`, nil)
	engine, _ := pullDaemon(t, nil, `{"errorDetail":{"message":"manifest unknown"},"error":"manifest unknown"}`)

	err := engine.ensureImage(t.Context(), "busybox:nope")
	var pullErr *ImagePullError
	require.ErrorAs(t, err, &pullErr)
	assert.Equal(t, "busybox:nope", pullErr.Image)
	assert.ErrorContains(t, err, "manifest unknown")
}

// Scenario: "Shared failure & later retry".
func TestARequestAfterAFailedPullPullsAgain(t *testing.T) {
	dockerConfig(t, `{}`, nil)
	log := &pullLog{}
	engine, _ := pullDaemonWith(t, DockerOptions{PullProgress: log.record}, nil, `{"errorDetail":{"message":"nope"}}`)

	require.Error(t, engine.ensureImage(t.Context(), "busybox:stable"))
	require.Error(t, engine.ensureImage(t.Context(), "busybox:stable"))

	assert.Equal(t, []string{"start", "end failed", "start", "end failed"}, log.lines())
}

// Scenario: "Credential helper".
func TestPullsUseACredentialHelper(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake credential helper is a shell script")
	}
	bin := t.TempDir()
	helper := "#!/bin/sh\nread server\n" +
		`printf '{"ServerURL":"%s","Username":"helper-robot","Secret":"helper-s3cret"}' "$server"` + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(bin, "docker-credential-fake"), []byte(helper), 0o755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	dockerConfig(t, `{"credHelpers":{"registry.example.com":"fake"}}`, nil)
	s, recorded := pullDaemon(t, nil)

	require.NoError(t, s.ensureImage(t.Context(), "registry.example.com/team/app@sha256:"+strings.Repeat("a", 64)))

	images, auths := recorded.snapshot()
	assert.Equal(t, []string{"registry.example.com/team/app"}, images)
	decoded, err := base64.URLEncoding.DecodeString(auths[0])
	require.NoError(t, err)
	var auth struct{ Username, Password string }
	require.NoError(t, json.Unmarshal(decoded, &auth))
	assert.Equal(t, "helper-robot", auth.Username)
	assert.Equal(t, "helper-s3cret", auth.Password)
}
