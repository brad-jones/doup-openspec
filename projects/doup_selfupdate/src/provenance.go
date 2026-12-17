package src

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"github.com/klauspost/compress/snappy"
	"github.com/sigstore/sigstore-go/pkg/bundle"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/tuf"
	"github.com/sigstore/sigstore-go/pkg/verify"
	"github.com/theupdateframework/go-tuf/v2/metadata/fetcher"
)

const (
	// Issuer is the OIDC issuer the certificate of a release's attestation must be issued for: GitHub Actions.
	Issuer = "https://token.actions.githubusercontent.com"
	// SANRegexp is what the certificate's subject alternative name must match: any workflow of doup's own repo.
	SANRegexp = `^https://github\.com/brad-jones/doup-openspec/`
	// PredicateType is the predicate type the attestation's statement must have: a SLSA provenance.
	PredicateType = "https://slsa.dev/provenance/v1"
)

// Verifier verifies one Sigstore bundle against an archive's `sha256` digest.
type Verifier interface {
	Verify(ctx context.Context, bundle []byte, sha256 []byte) error
}

type githubAttestations struct {
	Attestations []struct {
		Bundle    json.RawMessage `json:"bundle"`
		BundleURL string          `json:"bundle_url"`
	} `json:"attestations"`
}

// Verify verifies an archive's build provenance: it fetches the attestations GitHub has of the archive's `sha256`
// digest, & passes when any one of them passes the verifier. No attestation, or none passing, is a ProvenanceError.
func (c *Client) Verify(ctx context.Context, archive []byte) error {
	sum := sha256.Sum256(archive)
	digest := "sha256:" + hex.EncodeToString(sum[:])
	url := fmt.Sprintf("%s/repos/%s/attestations/%s", c.opts.APIURL, c.opts.Repo, digest)

	body, err := c.getAPI(ctx, url)
	if err != nil {
		if responseErr := (*ResponseError)(nil); errors.As(err, &responseErr) &&
			responseErr.Status == http.StatusNotFound {
			return &ProvenanceError{Digest: digest, Err: errors.New("GitHub has no attestation of it")}
		}
		return err
	}
	var found githubAttestations
	if err := json.Unmarshal(body, &found); err != nil {
		return fmt.Errorf("failed to read the attestations from %s: %w", url, err)
	}
	if len(found.Attestations) == 0 {
		return &ProvenanceError{Digest: digest, Err: errors.New("GitHub has no attestation of it")}
	}

	var last error
	for i, attestation := range found.Attestations {
		raw := []byte(attestation.Bundle)
		if len(bytes.TrimSpace(raw)) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			raw, err = c.fetchBundle(ctx, attestation.BundleURL)
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				last = fmt.Errorf("attestation %d: %w", i+1, err)
				continue
			}
		}
		err := c.verifier.Verify(ctx, raw, sum[:])
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		last = fmt.Errorf("attestation %d: %w", i+1, err)
	}
	return &ProvenanceError{Digest: digest, Err: last}
}

// fetchBundle gets a snappy compressed bundle from its `bundle_url`, without the token, as it isn't GitHub's API.
func (c *Client) fetchBundle(ctx context.Context, url string) ([]byte, error) {
	if url == "" {
		return nil, errors.New("it has neither a bundle nor a bundle_url")
	}
	resp, err := c.do(ctx, url, false, "application/octet-stream")
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, &ResponseError{URL: url, Status: resp.StatusCode}
	}
	var compressed bytes.Buffer
	if _, err := compressed.ReadFrom(resp.Body); err != nil {
		return nil, fmt.Errorf("failed to read the bundle from %s: %w", url, err)
	}
	decoded, err := snappy.Decode(nil, compressed.Bytes())
	if err != nil {
		return nil, fmt.Errorf("failed to decompress the bundle from %s: %w", url, err)
	}
	return decoded, nil
}

// fetchTrustedRoot gets the public-good trusted root through Sigstore's TUF repository, starting from the root embedded
// in sigstore-go, with no local cache so nothing is written. Tests swap it.
var fetchTrustedRoot = func(client *http.Client, userAgent string) (root.TrustedMaterial, error) {
	opts := tuf.DefaultOptions()
	opts.DisableLocalCache = true
	f := fetcher.NewDefaultFetcher()
	f.SetHTTPUserAgent(userAgent)
	f.SetHTTPClient(client)
	opts.Fetcher = f
	tufClient, err := tuf.New(opts)
	if err != nil {
		return nil, fmt.Errorf("failed to reach Sigstore's TUF repository: %w", err)
	}
	trusted, err := root.GetTrustedRoot(tufClient)
	if err != nil {
		return nil, fmt.Errorf("failed to get Sigstore's trusted root: %w", err)
	}
	return trusted, nil
}

// sigstoreVerifier verifies a bundle with sigstore-go: against the trusted root, with one signed certificate timestamp,
// one transparency log entry & one observer timestamp, for a certificate of issuer & a SAN matching sanRegexp, & a
// statement of predicateType about the archive's digest.
type sigstoreVerifier struct {
	issuer        string
	sanRegexp     string
	predicateType string

	// build gets the trusted root, on the first Verify that needs it, when trusted is nil.
	build   func() (root.TrustedMaterial, error)
	mu      sync.Mutex
	trusted root.TrustedMaterial
}

func newSigstoreVerifier(client *http.Client, userAgent string) *sigstoreVerifier {
	return &sigstoreVerifier{
		issuer:        Issuer,
		sanRegexp:     SANRegexp,
		predicateType: PredicateType,
		build:         func() (root.TrustedMaterial, error) { return fetchTrustedRoot(client, userAgent) },
	}
}

func (v *sigstoreVerifier) Verify(ctx context.Context, raw []byte, digest []byte) error {
	var b bundle.Bundle
	if err := b.UnmarshalJSON(raw); err != nil {
		return fmt.Errorf("invalid Sigstore bundle: %w", err)
	}
	trusted, err := v.trustedRoot(ctx)
	if err != nil {
		return err
	}
	verifier, err := verify.NewVerifier(trusted,
		verify.WithSignedCertificateTimestamps(1),
		verify.WithTransparencyLog(1),
		verify.WithObserverTimestamps(1),
	)
	if err != nil {
		return fmt.Errorf("failed to create the verifier: %w", err)
	}
	identity, err := verify.NewShortCertificateIdentity(v.issuer, "", "", v.sanRegexp)
	if err != nil {
		return fmt.Errorf("invalid certificate identity: %w", err)
	}
	result, err := verifier.Verify(&b, verify.NewPolicy(
		verify.WithArtifactDigest("sha256", digest),
		verify.WithCertificateIdentity(identity),
	))
	if err != nil {
		return err
	}
	if result.Statement == nil || result.Statement.GetPredicateType() != v.predicateType {
		got := ""
		if result.Statement != nil {
			got = result.Statement.GetPredicateType()
		}
		return fmt.Errorf("its statement's predicate type is %q, not %q", got, v.predicateType)
	}
	return nil
}

// trustedRoot is the trusted root, built once. The build takes no context, so it runs on a goroutine & a done ctx
// returns straight away, the abandoned build's result discarded.
func (v *sigstoreVerifier) trustedRoot(ctx context.Context) (root.TrustedMaterial, error) {
	v.mu.Lock()
	trusted := v.trusted
	v.mu.Unlock()
	if trusted != nil {
		return trusted, nil
	}

	type built struct {
		trusted root.TrustedMaterial
		err     error
	}
	done := make(chan built, 1)
	go func() {
		trusted, err := v.build()
		done <- built{trusted, err}
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case result := <-done:
		if result.err != nil {
			return nil, result.err
		}
		v.mu.Lock()
		if v.trusted == nil {
			v.trusted = result.trusted
		}
		trusted = v.trusted
		v.mu.Unlock()
		return trusted, nil
	}
}
