package tests

import (
	"os/exec"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
)

// TestColdPullProgress needs a daemon without the busybox image, eg: a fresh VM, & never removes images itself.
// Run it alone, before other tests pull the image.
func TestColdPullProgress(t *testing.T) {
	skipIfDockerDisabled(t)
	if exec.Command("docker", "image", "inspect", image).Run() == nil {
		t.Skipf("%s is already present, so there is no cold pull to watch", image)
	}
	var mu sync.Mutex
	var events []doupsandbox.PullEvent
	options := noReaper
	options.PullProgress = func(e doupsandbox.PullEvent) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, e)
	}
	rt := open(t, options)
	sandbox := newSandbox(t, rt, nil)

	_, err := run(t, sandbox, doupsandbox.Spec{Command: []string{"true"}})
	require.NoError(t, err)

	mu.Lock()
	defer mu.Unlock()
	require.GreaterOrEqual(t, len(events), 2)
	assert.Equal(t, doupsandbox.PullStarted, events[0].Kind)
	last := events[len(events)-1]
	assert.Equal(t, doupsandbox.PullEnded, last.Kind)
	assert.NoError(t, last.Err)
	for _, e := range events[1 : len(events)-1] {
		assert.NotEmpty(t, e.Part)
		assert.Contains(t, []doupsandbox.PullEventKind{doupsandbox.PullProgress, doupsandbox.PullPartDone}, e.Kind)
	}
	started := 0
	for _, e := range events {
		if e.Kind == doupsandbox.PullStarted {
			started++
		}
	}
	assert.Equal(t, 1, started)

	// A second run finds the image, so reports nothing more.
	before := len(events)
	mu.Unlock()
	_, err = run(t, sandbox, doupsandbox.Spec{Command: []string{"true"}})
	mu.Lock()
	require.NoError(t, err)
	assert.Len(t, events, before, "a cached image is not reported")
}
