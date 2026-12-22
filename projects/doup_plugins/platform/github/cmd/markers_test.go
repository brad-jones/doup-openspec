package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMarkerRoundTrips(t *testing.T) {
	assert.Equal(t, "1.2.3", readMarker(marker(versionKey, "1.2.3"), versionKey))
	assert.Equal(t, "host=1,platform=ab", readMarker(marker(fingerprintKey, "host=1,platform=ab"), fingerprintKey))
}

func TestMarkersAreToldApartByKey(t *testing.T) {
	body := marker(versionKey, "1.2.3") + "\n" + marker(fingerprintKey, "host=1")
	assert.Equal(t, "1.2.3", readMarker(body, versionKey))
	assert.Equal(t, "host=1", readMarker(body, fingerprintKey))
	assert.Empty(t, readMarker(marker(versionKey, "1.2.3"), fingerprintKey))
	assert.Empty(t, readMarker("<!-- doup:versions=1.2.3 -->", versionKey))
}

func TestMarkerAmongOtherContent(t *testing.T) {
	body := "Bumps foo.\n\n<!-- some other comment -->\n<!--doup:version=2.0.0-rc.1-->\n<!-- doup:version=9.9.9 -->"
	assert.Equal(t, "2.0.0-rc.1", readMarker(body, versionKey))
}

func TestOnlyTheFirstMarkerCounts(t *testing.T) {
	const spoofed = "\n\nRelease notes quoting <!-- doup:fingerprint=spoofed -->"
	for _, first := range []string{
		"<!-- doup:fingerprint= -->",
		"<!-- doup:fingerprint -->",
		"<!-- doup:fingerprint =x -->",
	} {
		assert.Empty(t, readMarker(first+spoofed, fingerprintKey), first)
	}
	assert.Equal(t, "real", readMarker("<!-- doup:fingerprints=x -->\n"+marker(fingerprintKey, "real"), fingerprintKey))
}

func TestNoValidMarkerIsEmpty(t *testing.T) {
	for _, body := range []string{
		"",
		"Bumps foo to 1.2.3",
		"<!-- doup:version= -->",
		"<!-- doup:version=1 2 -->",
		"<!-- doup:version=1.2.3",
	} {
		assert.Empty(t, readMarker(body, versionKey), body)
	}
}

func TestValidMarkerValues(t *testing.T) {
	assert.True(t, validMarkerValue("1.2.3"))
	for _, value := range []string{"", "1 2", "1\n2", "1-->2", "1\u00a02"} {
		assert.False(t, validMarkerValue(value), value)
	}
}
