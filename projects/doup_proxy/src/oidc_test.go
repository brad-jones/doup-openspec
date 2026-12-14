package src

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type cannedResponse struct {
	status int
	body   string
}

type recordedRequest struct {
	method string
	url    string
	header http.Header
	body   string
}

// fakeEndpoints answers every request with the next canned response, recording the requests.
type fakeEndpoints struct {
	mu        sync.Mutex
	responses []cannedResponse
	requests  []recordedRequest
}

func newFakeEndpoints(responses ...cannedResponse) (*fakeEndpoints, *http.Client) {
	fake := &fakeEndpoints{responses: responses}
	return fake, &http.Client{Transport: fake}
}

func (f *fakeEndpoints) RoundTrip(req *http.Request) (*http.Response, error) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, recordedRequest{req.Method, req.URL.String(), req.Header.Clone(), string(body)})
	if len(f.responses) == 0 {
		return nil, errors.New("an unexpected request to " + req.URL.String())
	}
	next := f.responses[0]
	f.responses = f.responses[1:]
	return &http.Response{
		StatusCode: next.status,
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader(next.body)),
		Request:    req,
	}, nil
}

func (f *fakeEndpoints) request(i int) recordedRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.requests[i]
}

func (f *fakeEndpoints) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

func idTokens(audiences *[]string) IDTokenSource {
	var mu sync.Mutex
	return func(_ context.Context, audience string) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		*audiences = append(*audiences, audience)
		return "id-token", nil
	}
}

// Scenario: Azure exchange
func TestAzure(t *testing.T) {
	fake, client := newFakeEndpoints(cannedResponse{200, `{"access_token":"az","expires_in":3600}`})
	credential := OIDCCredential{Azure: &OIDCCredentialAzure{TenantID: "t", ClientID: "c"}}
	token, err := Exchange(t.Context(), credential, "id", client)
	require.NoError(t, err)
	assert.Equal(t, "az", token.Token)
	assert.WithinDuration(t, time.Now().Add(time.Hour), token.ExpiresAt, time.Minute)
	request := fake.request(0)
	assert.Equal(t, "POST", request.method)
	assert.Equal(t, "https://login.microsoftonline.com/t/oauth2/v2.0/token", request.url)
	assert.Contains(t, request.body, "client_assertion=id")
	assert.Contains(t, request.body, "client_id=c")
	assert.Equal(t, "api://AzureADTokenExchange", AudienceFor(credential))
	assert.NotContains(t, token.String(), "az")
}

func TestJfrog(t *testing.T) {
	fake, client := newFakeEndpoints(cannedResponse{200, `{"access_token":"jf"}`})
	credential := OIDCCredential{Jfrog: &OIDCCredentialJfrog{
		URL: "https://acme.jfrog.io/", ProviderName: "gh", Audience: ptr("aud"),
	}}
	token, err := Exchange(t.Context(), credential, "id", client)
	require.NoError(t, err)
	assert.Equal(t, "jf", token.Token)
	assert.True(t, token.ExpiresAt.After(time.Now().Add(23*time.Hour)))
	request := fake.request(0)
	assert.Equal(t, "https://acme.jfrog.io/access/api/v1/oidc/token", request.url)
	var body map[string]any
	require.NoError(t, json.Unmarshal([]byte(request.body), &body))
	assert.Equal(t, "gh", body["provider_name"])
	assert.Equal(t, "aud", body["audience"])
	assert.NotContains(t, body, "identity_mapping_name")
	assert.Equal(t, "aud", AudienceFor(credential))
}

const stsResponse = `<AssumeRoleWithWebIdentityResponse xmlns="https://sts.amazonaws.com/doc/2011-06-15/">
	<AssumeRoleWithWebIdentityResult><Credentials>
		<AccessKeyId>AKID</AccessKeyId><SecretAccessKey>SECRET</SecretAccessKey><SessionToken>SESSION</SessionToken>
	</Credentials></AssumeRoleWithWebIdentityResult></AssumeRoleWithWebIdentityResponse>`

func awsCredential() OIDCCredential {
	return OIDCCredential{Aws: &OIDCCredentialAws{
		Region: "us-east-1", AccountID: "123456789012", RoleName: "role", Domain: "dom", DomainOwner: "123456789012",
	}}
}

func TestAWS(t *testing.T) {
	fake, client := newFakeEndpoints(
		cannedResponse{200, stsResponse},
		cannedResponse{200, `{"authorizationToken":"ca","expiration":32503680000}`},
	)
	credential := awsCredential()
	token, err := Exchange(t.Context(), credential, "id", client)
	require.NoError(t, err)
	assert.Equal(t, "ca", token.Token)
	assert.Equal(t, int64(32503680000), token.ExpiresAt.Unix())
	request := fake.request(0)
	assert.Equal(t, "https://sts.amazonaws.com/", request.url)
	assert.Contains(t, request.body, "RoleArn=arn%3Aaws%3Aiam%3A%3A123456789012%3Arole%2Frole")
	assert.Contains(t, request.body, "WebIdentityToken=id")

	request = fake.request(1)
	assert.Equal(t, "POST", request.method)
	assert.Equal(t,
		"https://codeartifact.us-east-1.amazonaws.com/v1/authorization-token?domain=dom&domain-owner=123456789012",
		request.url)
	authorization := request.header.Get("Authorization")
	assert.True(t, strings.HasPrefix(authorization, "AWS4-HMAC-SHA256 Credential=AKID/"), authorization)
	assert.Contains(t, authorization, "/us-east-1/codeartifact/aws4_request")
	assert.Equal(t, "SESSION", request.header.Get("X-Amz-Security-Token"))

	fake, client = newFakeEndpoints(cannedResponse{200, `<AssumeRoleWithWebIdentityResponse/>`})
	_, err = Exchange(t.Context(), credential, "id", client)
	assert.EqualError(t, err, "AWS STS returned an invalid response: AccessKeyId is missing")
	assert.Equal(t, 1, fake.count())
}

func TestCloudsmith(t *testing.T) {
	fake, client := newFakeEndpoints(cannedResponse{200, `{"token":"cs"}`})
	credential := OIDCCredential{Cloudsmith: &OIDCCredentialCloudsmith{
		Namespace: "ns", ServiceSlug: "svc", Audience: "aud",
	}}
	token, err := Exchange(t.Context(), credential, "id", client)
	require.NoError(t, err)
	assert.Equal(t, "cs", token.Token)
	assert.Equal(t, "https://api.cloudsmith.io/openid/ns/", fake.request(0).url)
	assert.Equal(t, "aud", AudienceFor(credential))
}

func TestGCPWithAndWithoutImpersonation(t *testing.T) {
	provider := "projects/1/locations/global/workloadIdentityPools/p/providers/x"
	direct := OIDCCredential{Gcp: &OIDCCredentialGcp{WorkloadIdentityProvider: provider}}
	fake, client := newFakeEndpoints(cannedResponse{200, `{"access_token":"fed","expires_in":3600}`})
	token, err := Exchange(t.Context(), direct, "id", client)
	require.NoError(t, err)
	assert.Equal(t, "fed", token.Token)
	var body map[string]any
	require.NoError(t, json.Unmarshal([]byte(fake.request(0).body), &body))
	assert.Equal(t, "//iam.googleapis.com/"+provider, body["audience"])
	assert.Equal(t, "//iam.googleapis.com/"+provider, AudienceFor(direct))
	assert.Equal(t, 4*time.Minute, refreshBuffer(direct))

	impersonated := OIDCCredential{Gcp: &OIDCCredentialGcp{
		WorkloadIdentityProvider: provider,
		ServiceAccount:           ptr("sa@x"),
	}}
	fake, client = newFakeEndpoints(
		cannedResponse{200, `{"access_token":"fed"}`},
		cannedResponse{200, `{"accessToken":"sa","expireTime":"2999-01-01T00:00:00Z"}`},
	)
	token, err = Exchange(t.Context(), impersonated, "id", client)
	require.NoError(t, err)
	assert.Equal(t, "sa", token.Token)
	assert.Equal(t, 2999, token.ExpiresAt.Year())
	assert.Equal(t, "Bearer fed", fake.request(1).header.Get("Authorization"))
	assert.True(t, strings.HasSuffix(fake.request(1).url, "/serviceAccounts/sa@x:generateAccessToken"))
	assert.Equal(t, 5*time.Minute, refreshBuffer(impersonated))
}

func TestFailuresSayWhoFailedWithoutTheToken(t *testing.T) {
	credential := OIDCCredential{Azure: &OIDCCredentialAzure{TenantID: "t", ClientID: "c"}}
	_, client := newFakeEndpoints(cannedResponse{401, "nope"})
	_, err := Exchange(t.Context(), credential, "secret-id-token", client)
	assert.EqualError(t, err, "Azure AD returned status 401: nope")

	_, client = newFakeEndpoints(cannedResponse{200, "{}"})
	_, err = Exchange(t.Context(), credential, "id", client)
	assert.EqualError(t, err, "Azure AD returned an invalid response: access_token is missing")
}

// Scenario: Near expiry
func TestTokensAreReusedUntilTheyAreAboutToExpire(t *testing.T) {
	_, client := newFakeEndpoints(
		cannedResponse{200, `{"access_token":"one","expires_in":3600}`},
		cannedResponse{200, `{"access_token":"two","expires_in":3600}`},
		cannedResponse{200, `{"access_token":"short","expires_in":60}`},
	)
	var audiences []string
	credential := OIDCCredential{Azure: &OIDCCredentialAzure{TenantID: "t", ClientID: "c"}}
	token := NewOIDCToken(credential, idTokens(&audiences), client)
	for range 2 {
		assert.Equal(t, "one", must(token.Get(t.Context())))
	}
	assert.Equal(t, []string{"api://AzureADTokenExchange"}, audiences)

	// A token that expires in 4 minutes is within the 5 minute buffer, so it's minted again first.
	token.current.ExpiresAt = time.Now().Add(4 * time.Minute)
	assert.Equal(t, "two", must(token.Get(t.Context())))

	_, err := NewOIDCToken(credential, idTokens(&audiences), client).Get(t.Context())
	var tooSoon *ExpiresTooSoonError
	require.ErrorAs(t, err, &tooSoon)
	assert.Equal(t, "azure", tooSoon.Provider)

	_, err = NewOIDCToken(credential, nil, client).Get(t.Context())
	assert.ErrorIs(t, err, ErrNoIDToken)
}

// oidcEnv is a session with an aws secret for its CodeArtifact host, minted through fake endpoints.
type oidcEnv struct {
	*testEnv
	dest        *destination
	port        uint16
	fake        *fakeEndpoints
	session     *Session
	placeholder string
	mu          sync.Mutex
	asked       [][2]string
}

func newOIDCEnv(t *testing.T, responses ...cannedResponse) *oidcEnv {
	t.Helper()
	env := &oidcEnv{testEnv: newTestEnv(t), dest: &destination{}}
	env.port = env.server(env.dest, true)
	env.fake, env.deps.fetch = newFakeEndpoints(responses...)
	env.deps.idToken = func(_ context.Context, sessionID, audience string) (string, error) {
		env.mu.Lock()
		defer env.mu.Unlock()
		env.asked = append(env.asked, [2]string{sessionID, audience})
		return "id-token", nil
	}
	credential := awsCredential()
	env.session = env.testEnv.session(SessionConfig{Secrets: []SecretConfig{{
		Name: "codeartifact", Hosts: rules(t, "my-domain-123456789012.d.codeartifact.us-east-1.amazonaws.com"),
		OIDC: &credential,
	}}})
	env.placeholder = env.session.Placeholders()["codeartifact"]
	return env
}

func (e *oidcEnv) get() (*http.Response, error) {
	resp, _, err := e.send(e.session, http.MethodGet, SchemeHTTPS,
		"my-domain-123456789012.d.codeartifact.us-east-1.amazonaws.com", e.port, "/",
		headers("Authorization", "Bearer "+e.placeholder), "")
	return resp, err
}

var awsMinted = []cannedResponse{
	{200, stsResponse},
	{200, `{"authorizationToken":"minted-codeartifact-token","expiration":32503680000}`},
}

// Scenario: First use
// Scenario: Default AWS audience
func TestOIDCSecretsAreMintedOnFirstUse(t *testing.T) {
	env := newOIDCEnv(t, awsMinted...)
	assert.Zero(t, env.fake.count())
	_, err := env.get()
	require.NoError(t, err)
	assert.Equal(t, "Bearer minted-codeartifact-token", env.dest.last().header.Get("Authorization"))
	assert.Equal(t, [][2]string{{"plugin-1", "sts.amazonaws.com"}}, env.asked)
	assert.Equal(t, []string{"codeartifact"}, env.lastReport().SecretsUsed)

	// The minted value is then scrubbed from responses like any other.
	env.dest.respond = func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "echo minted-codeartifact-token")
	}
	_, body, err := env.send(env.session, http.MethodGet, SchemeHTTPS,
		"my-domain-123456789012.d.codeartifact.us-east-1.amazonaws.com", env.port, "/", nil, "")
	require.NoError(t, err)
	assert.Equal(t, "echo "+env.placeholder, body)
}

// Scenario: Never used
func TestUnusedOIDCSecretsAreNeverMinted(t *testing.T) {
	env := newOIDCEnv(t)
	env.session.close()
	assert.Zero(t, env.fake.count())
	assert.Empty(t, env.asked)
}

// Scenario: Concurrent first requests
func TestConcurrentRequestsShareOneMint(t *testing.T) {
	env := newOIDCEnv(t, awsMinted...)
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			_, err := env.get()
			assert.NoError(t, err)
		})
	}
	wg.Wait()
	assert.Equal(t, 2, env.fake.count(), "one STS & one CodeArtifact request")
	assert.Len(t, env.asked, 1)
	require.Equal(t, 10, env.dest.count())
	for _, request := range env.dest.requests {
		assert.Equal(t, "Bearer minted-codeartifact-token", request.header.Get("Authorization"))
	}
}

// Scenario: No ID token
func TestAFailedExchangeFailsTheRequest(t *testing.T) {
	env := newOIDCEnv(t)
	env.deps.idToken = nil
	env.session = env.testEnv.session(SessionConfig{ID: "no-token", Secrets: []SecretConfig{{
		Name: "codeartifact", Hosts: rules(t, "my-domain-123456789012.d.codeartifact.us-east-1.amazonaws.com"),
		OIDC: ptr(awsCredential()),
	}}})
	env.session.secrets[0].oidc.idTokens = func(context.Context, string) (string, error) {
		return "", errors.New("the host has no ID token")
	}
	env.placeholder = env.session.Placeholders()["codeartifact"]
	_, err := env.get()
	var sendErr *SendError
	require.ErrorAs(t, err, &sendErr)
	assert.Equal(t, http.StatusBadGateway, sendErr.Status)
	report := env.lastReport()
	assert.Equal(t, DecisionError, report.Decision)
	assert.Contains(t, *report.Reason, "no OIDC ID token was available")
	assert.Zero(t, env.dest.count())
}

// Scenario: Exchange with a restricted plugin
func TestExchangesAreTheProxysOwnRequests(t *testing.T) {
	env := newTestEnv(t)
	sts := &destination{respond: func(w http.ResponseWriter, r *http.Request) {
		if r.Host == "sts.amazonaws.com" {
			_, _ = io.WriteString(w, stsResponse)
			return
		}
		_, _ = io.WriteString(w, `{"authorizationToken":"minted","expiration":32503680000}`)
	}}
	stsPort := env.server(sts, true)
	dest := &destination{}
	port := env.server(dest, true)
	// The exchanges' URLs are fixed, so their connections are sent to the test's server instead.
	transport := env.deps.fetch.Transport.(*http.Transport)
	dial := transport.DialContext
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, _, _ := net.SplitHostPort(addr)
		return dial(ctx, network, net.JoinHostPort(host, strconv.Itoa(int(stsPort))))
	}
	env.deps.idToken = func(context.Context, string, string) (string, error) { return "id-token", nil }
	host := "my-domain-123456789012.d.codeartifact.us-east-1.amazonaws.com"
	session := env.session(SessionConfig{Allow: rules(t, host), Secrets: []SecretConfig{{
		Name: "codeartifact", Hosts: rules(t, host), OIDC: ptr(awsCredential()),
	}}})

	_, _, err := env.send(session, http.MethodGet, SchemeHTTPS, host, port, "/",
		headers("Authorization", "Bearer "+session.Placeholders()["codeartifact"]), "")
	require.NoError(t, err)
	assert.Equal(t, "Bearer minted", dest.last().header.Get("Authorization"))
	assert.Equal(t, 2, sts.count())
	assert.Equal(t, 1, env.reportCount(), "only the plugin's own request is reported")

	// But they never reach the proxy's own addresses.
	own := newFetchClient(fixedResolver("172.18.0.2"), env.own, env.roots)
	_, err = own.Get("https://sts.amazonaws.com/")
	assert.ErrorIs(t, err, ErrOwnAddress)
}

func TestOIDCTokensAreMintedOnce(t *testing.T) {
	var calls atomic.Int32
	_, client := newFakeEndpoints(cannedResponse{200, `{"access_token":"one","expires_in":3600}`})
	token := NewOIDCToken(OIDCCredential{Azure: &OIDCCredentialAzure{}}, func(context.Context, string) (string,
		error,
	) {
		calls.Add(1)
		time.Sleep(10 * time.Millisecond)
		return "id", nil
	}, client)
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() { _, _ = token.Get(t.Context()) })
	}
	wg.Wait()
	assert.Equal(t, int32(1), calls.Load())
}
