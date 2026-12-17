package src

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/klauspost/compress/snappy"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The sha256 of release v0.1.2's doup-linux-amd64.tar.gz, which testdata's bundle attests.
const fixtureDigest = "a63a08dcbe5676304e1cd8e1c46da8013b7aa2aa893c3d7caa9d916099105c35"

func fixtureBundle(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "doup-linux-amd64.tar.gz.sigstore.json"))
	require.NoError(t, err)
	return data
}

func fixtureRoot(t *testing.T) root.TrustedMaterial {
	t.Helper()
	trusted, err := root.NewTrustedRootFromPath(filepath.Join("testdata", "trusted_root.json"))
	require.NoError(t, err)
	return trusted
}

func fixtureVerifier(t *testing.T) *sigstoreVerifier {
	t.Helper()
	return &sigstoreVerifier{
		issuer:        Issuer,
		sanRegexp:     SANRegexp,
		predicateType: PredicateType,
		trusted:       fixtureRoot(t),
		build:         func() (root.TrustedMaterial, error) { panic("the fixture's trusted root is set") },
	}
}

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	require.NoError(t, err)
	return b
}

func TestGenuineArchive(t *testing.T) {
	err := fixtureVerifier(t).Verify(context.Background(), fixtureBundle(t), mustHex(t, fixtureDigest))
	require.NoError(t, err)
}

func TestArchiveOfAnotherDigest(t *testing.T) {
	other := sha256Digest([]byte("tampered"))
	err := fixtureVerifier(t).Verify(context.Background(), fixtureBundle(t), mustHex(t, other[len("sha256:"):]))
	require.ErrorContains(t, err, "digest does not match")
}

func TestAttestedByAnotherRepo(t *testing.T) {
	v := fixtureVerifier(t)
	v.sanRegexp = `^https://github\.com/someone/else/`
	err := v.Verify(context.Background(), fixtureBundle(t), mustHex(t, fixtureDigest))
	require.ErrorContains(t, err, "expected SAN value to match")
}

func TestAnotherPredicateType(t *testing.T) {
	v := fixtureVerifier(t)
	v.predicateType = "https://in-toto.io/attestation/release/v0.1"
	err := v.Verify(context.Background(), fixtureBundle(t), mustHex(t, fixtureDigest))
	require.Error(t, err)
	assert.Contains(t, err.Error(), PredicateType)
}

// fakeVerifier records the bundles it's given, & passes the one equal to pass.
type fakeVerifier struct {
	pass    string
	bundles []string
}

func (f *fakeVerifier) Verify(_ context.Context, bundle []byte, _ []byte) error {
	f.bundles = append(f.bundles, string(bundle))
	if string(bundle) == f.pass {
		return nil
	}
	return errors.New("bundle " + string(bundle) + " didn't verify")
}

func attestationsPath(archive []byte) string {
	return "/repos/brad-jones/doup-openspec/attestations/" + sha256Digest(archive)
}

func TestVerifyTriesEachBundle(t *testing.T) {
	archive := []byte("archive")
	gh := newFakeGitHub(t)
	gh.json(attestationsPath(archive), http.StatusOK, map[string]any{"attestations": []map[string]any{
		{"bundle": map[string]any{"n": 1}}, {"bundle": map[string]any{"n": 2}},
	}})
	verifier := &fakeVerifier{pass: `{"n":2}`}

	err := gh.client(Options{Verifier: verifier, Token: "ghp_secret"}).Verify(context.Background(), archive)
	require.NoError(t, err)
	assert.Equal(t, []string{`{"n":1}`, `{"n":2}`}, verifier.bundles)
	assert.Equal(t, "Bearer ghp_secret", gh.request(attestationsPath(archive)).Get("Authorization"))
}

func TestVerifyFailsAsAProvenanceError(t *testing.T) {
	archive := []byte("archive")
	cases := map[string]func(gh *fakeGitHub){
		"Not found": func(gh *fakeGitHub) {
			gh.json(attestationsPath(archive), http.StatusNotFound, map[string]any{"message": "Not Found"})
		},
		"Empty list": func(gh *fakeGitHub) {
			gh.json(attestationsPath(archive), http.StatusOK, map[string]any{"attestations": []any{}})
		},
		"Every bundle fails": func(gh *fakeGitHub) {
			gh.json(attestationsPath(archive), http.StatusOK, map[string]any{"attestations": []map[string]any{
				{"bundle": map[string]any{"n": 1}}, {"bundle": map[string]any{"n": 2}},
			}})
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			gh := newFakeGitHub(t)
			setup(gh)

			err := gh.client(Options{Verifier: &fakeVerifier{}}).Verify(context.Background(), archive)
			var provenance *ProvenanceError
			require.ErrorAs(t, err, &provenance)
			assert.Contains(t, err.Error(), "couldn't be verified")
			assert.Contains(t, err.Error(), sha256Digest(archive))
		})
	}
}

func TestVerifyRateLimited(t *testing.T) {
	archive := []byte("archive")
	for _, status := range []int{http.StatusForbidden, http.StatusTooManyRequests} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			gh := newFakeGitHub(t)
			gh.json(attestationsPath(archive), status, map[string]any{})

			err := gh.client(Options{Verifier: &fakeVerifier{}}).Verify(context.Background(), archive)
			var limited *RateLimitError
			require.ErrorAs(t, err, &limited)
			assert.Contains(t, err.Error(), "GITHUB_TOKEN")
		})
	}
}

func TestVerifyReadsANullBundleFromItsURL(t *testing.T) {
	archive := []byte("archive")
	gh := newFakeGitHub(t)
	gh.json(attestationsPath(archive), http.StatusOK, map[string]any{"attestations": []map[string]any{
		{"bundle": nil, "bundle_url": gh.URL + "/blob/bundle.json.sn"},
	}})
	gh.handle("/blob/bundle.json.sn", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(snappy.Encode(nil, []byte(`{"from":"url"}`)))
	})
	verifier := &fakeVerifier{pass: `{"from":"url"}`}

	err := gh.client(Options{Verifier: verifier, Token: "ghp_secret"}).Verify(context.Background(), archive)
	require.NoError(t, err)
	assert.Equal(t, []string{`{"from":"url"}`}, verifier.bundles)
	assert.Empty(t, gh.request("/blob/bundle.json.sn").Get("Authorization"))
}

// swapTrustedRoot replaces how the default verifier gets its trusted root for one test.
func swapTrustedRoot(t *testing.T, fetch func() (root.TrustedMaterial, error)) {
	t.Helper()
	original := fetchTrustedRoot
	fetchTrustedRoot = func(*http.Client, string) (root.TrustedMaterial, error) { return fetch() }
	t.Cleanup(func() { fetchTrustedRoot = original })
}

func TestDefaultVerifierIsBuiltOnTheFirstVerify(t *testing.T) {
	trusted := fixtureRoot(t)
	var builds atomic.Int32
	swapTrustedRoot(t, func() (root.TrustedMaterial, error) {
		builds.Add(1)
		return trusted, nil
	})
	archive := []byte("archive")
	gh := newFakeGitHub(t)
	gh.json(attestationsPath(archive), http.StatusOK, map[string]any{"attestations": []map[string]any{
		{"bundle": jsonRaw(fixtureBundle(t))},
	}})

	client := gh.client(Options{})
	assert.Equal(t, int32(0), builds.Load())

	// The fixture bundle doesn't attest this archive, so each Verify fails, but only after the trusted root is built.
	for range 2 {
		var provenance *ProvenanceError
		require.ErrorAs(t, client.Verify(context.Background(), archive), &provenance)
	}
	assert.Equal(t, int32(1), builds.Load())
}

func TestVerifyIsCancelledWhileTheTrustedRootIsBuilt(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	started := make(chan struct{})
	swapTrustedRoot(t, func() (root.TrustedMaterial, error) {
		close(started)
		<-release
		return nil, errors.New("released")
	})
	archive := []byte("archive")
	gh := newFakeGitHub(t)
	gh.json(attestationsPath(archive), http.StatusOK, map[string]any{"attestations": []map[string]any{
		{"bundle": jsonRaw(fixtureBundle(t))},
	}})

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-started
		cancel()
	}()
	begin := time.Now()
	err := gh.client(Options{}).Verify(ctx, archive)
	require.ErrorIs(t, err, context.Canceled)
	assert.Less(t, time.Since(begin), 5*time.Second)
}

// jsonRaw embeds raw JSON as is in a fakeGitHub.json body.
type jsonRaw []byte

func (j jsonRaw) MarshalJSON() ([]byte, error) { return j, nil }
