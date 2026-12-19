package src

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Scenarios: "Labelled image" & "Image not pulled yet": the image is ensured, as a container's would be, then its
// labels are read.
func TestImageLabelsEnsuresTheImageFirst(t *testing.T) {
	rt, fake := newFakeRuntime(t, nil)
	const image = "registry.example.com/plugin@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	fake.labels[image] = map[string]string{"dev.doup.notes.github": "github@sha256:abc"}

	labels, err := rt.ImageLabels(t.Context(), image)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"dev.doup.notes.github": "github@sha256:abc"}, labels)
	assert.Equal(t, []string{"ensureImage " + image, "imageLabels " + image}, fake.recorded())
}

func TestImageLabelsOfAnUnlabelledImageAreEmpty(t *testing.T) {
	rt, _ := newFakeRuntime(t, nil)
	labels, err := rt.ImageLabels(t.Context(), "busybox:stable")
	require.NoError(t, err)
	assert.NotNil(t, labels)
	assert.Empty(t, labels)
}

// Scenario: "Local identity".
func TestImageLabelsOfALocalImageIDNeverPull(t *testing.T) {
	rt, fake := newFakeRuntime(t, nil)
	fake.images[localID] = localID
	fake.labels[localID] = map[string]string{"a": "b"}

	labels, err := rt.ImageLabels(t.Context(), localID)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"a": "b"}, labels)
	assert.Zero(t, countCalls(fake.recorded(), "ensureImage"))
}

// Scenario: "Missing image".
func TestImageLabelsOfAMissingImageIsAnImagePullError(t *testing.T) {
	rt, fake := newFakeRuntime(t, nil)
	fake.pullErr = &ImagePullError{Image: "ghcr.io/acme/missing:1", Err: errors.New("not found")}

	_, err := rt.ImageLabels(t.Context(), "ghcr.io/acme/missing:1")
	var pullErr *ImagePullError
	require.ErrorAs(t, err, &pullErr)
	assert.Equal(t, "ghcr.io/acme/missing:1", pullErr.Image)
	assert.Zero(t, countCalls(fake.recorded(), "imageLabels"))
}

func TestImageLabelsNeedsAnImage(t *testing.T) {
	rt, _ := newFakeRuntime(t, nil)
	_, err := rt.ImageLabels(t.Context(), "")
	var invalid *InvalidSpecError
	require.ErrorAs(t, err, &invalid)
}
