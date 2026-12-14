package src

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// received is what a destination got.
type received struct {
	uri           string
	header        http.Header
	body          []byte
	contentLength int64
}

// destination records what it receives & answers with respond.
type destination struct {
	mu       sync.Mutex
	requests []received
	respond  func(w http.ResponseWriter, r *http.Request)
}

func (d *destination) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	d.mu.Lock()
	d.requests = append(d.requests, received{r.RequestURI, r.Header.Clone(), body, r.ContentLength})
	respond := d.respond
	d.mu.Unlock()
	if respond != nil {
		respond(w, r)
	}
}

func (d *destination) last() received {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.requests[len(d.requests)-1]
}

func (d *destination) count() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.requests)
}

// secretEnv is a session with one secret for api.example.com, whose destination is dest.
type secretEnv struct {
	*testEnv
	dest        *destination
	port        uint16
	session     *Session
	placeholder string
	value       string
}

func newSecretEnv(t *testing.T, value string) *secretEnv {
	t.Helper()
	env := newTestEnv(t)
	dest := &destination{}
	port := env.server(dest, true)
	session := env.session(SessionConfig{Secrets: []SecretConfig{{
		Name: "token", Hosts: rules(t, "api.example.com"), Value: SecretValue(value),
	}}})
	return &secretEnv{env, dest, port, session, session.Placeholders()["token"], value}
}

func (e *secretEnv) get(path string, header http.Header) (*http.Response, string, error) {
	return e.send(e.session, http.MethodGet, SchemeHTTPS, "api.example.com", e.port, path, header, "")
}

func (e *secretEnv) post(header http.Header, body string) (*http.Response, string, error) {
	return e.send(e.session, http.MethodPost, SchemeHTTPS, "api.example.com", e.port, "/", header, body)
}

const longValue = "ghp_0123456789abcdefghijklmnopqrstuvwxyzAB" // 42 characters

// Scenario: Long token
// Scenario: Short token
func TestPlaceholdersAreAtLeast40CharactersOrAsLongAsTheValue(t *testing.T) {
	assert.Len(t, mintPlaceholder(placeholderLength(strings.Repeat("v", 40))), 40)
	assert.Len(t, mintPlaceholder(placeholderLength(strings.Repeat("v", 100))), 100)
	assert.Len(t, mintPlaceholder(placeholderLength("12345678")), 40)
	alphabet := regexp.MustCompile(`^doup_[A-Za-z0-9]+$`)
	seen := map[string]bool{}
	for range 1000 {
		placeholder := mintPlaceholder(40)
		assert.Regexp(t, alphabet, placeholder)
		assert.False(t, seen[placeholder])
		seen[placeholder] = true
	}

	env := newTestEnv(t)
	session := env.session(SessionConfig{Secrets: []SecretConfig{
		{Name: "short", Hosts: rules(t, "a.example.com"), Value: "12345678"},
		{Name: "long", Hosts: rules(t, "a.example.com"), Value: SecretValue(strings.Repeat("v", 40))},
		{Name: "oidc", Hosts: rules(t, "a.example.com"), OIDC: &OIDCCredential{Azure: &OIDCCredentialAzure{}}},
	}})
	assert.Len(t, session.Placeholders()["short"], 40)
	assert.Len(t, session.Placeholders()["long"], 40)
	assert.Len(t, session.Placeholders()["oidc"], 40)
}

func TestSecretValuesNeverFormat(t *testing.T) {
	value := SecretValue("hunter2-secret")
	holder := struct{ Value SecretValue }{value}
	for _, text := range []string{
		fmt.Sprint(value), fmt.Sprintf("%v %s %q %x %#v %+v", value, value, value, value, value, holder),
		string(must(json.Marshal(holder))),
	} {
		assert.NotContains(t, text, "hunter2")
	}
	var logs bytes.Buffer
	slog.New(slog.NewJSONHandler(&logs, nil)).Info("x", "value", value)
	assert.NotContains(t, logs.String(), "hunter2")
	assert.Equal(t, "hunter2-secret", value.Reveal())
}

// Scenario: Bearer token
func TestPlaceholdersInHeadersAreSwapped(t *testing.T) {
	env := newSecretEnv(t, longValue)
	_, _, err := env.get("/", headers("Authorization", "Bearer "+env.placeholder, "X-Other", "keep"))
	require.NoError(t, err)
	assert.Equal(t, "Bearer "+longValue, env.dest.last().header.Get("Authorization"))
	assert.Equal(t, "keep", env.dest.last().header.Get("X-Other"))
	assert.Equal(t, []string{"token"}, env.lastReport().SecretsUsed)
}

// Scenario: Basic credentials
func TestPlaceholdersInBase64HeadersAreSwapped(t *testing.T) {
	env := newSecretEnv(t, "s3cr3t!")
	encoded := base64.StdEncoding.EncodeToString([]byte("user:" + env.placeholder))
	_, _, err := env.get("/", headers("Authorization", "Basic "+encoded))
	require.NoError(t, err)
	assert.Equal(t, "Basic "+base64.StdEncoding.EncodeToString([]byte("user:s3cr3t!")),
		env.dest.last().header.Get("Authorization"))

	placeholder := "doup_0123456789abcdef0123456789abcdef01234567"
	urlEncoded := base64.RawURLEncoding.EncodeToString([]byte("??>>" + placeholder))
	header := headers("X-Token", urlEncoded)
	require.NoError(t, injectSecrets(header, []replacement{{placeholder, "s3cr3t"}}))
	assert.Equal(t, base64.RawURLEncoding.EncodeToString([]byte("??>>s3cr3t")), header.Get("X-Token"))
}

func TestWordsAreNotMistakenForBase64(t *testing.T) {
	header := headers("User-Agent", "Mozilla/5.0 something-else")
	require.NoError(t, injectSecrets(header, []replacement{{"doup_x", "x"}}))
	assert.Equal(t, "Mozilla/5.0 something-else", header.Get("User-Agent"))
}

func TestSecretsThatWouldBreakAHeaderAreAnError(t *testing.T) {
	header := headers("Authorization", "Bearer P")
	err := injectSecrets(header, []replacement{{"P", "a\nb"}})
	var invalid *InvalidHeaderError
	require.ErrorAs(t, err, &invalid)
	assert.NotContains(t, err.Error(), "a\nb")
}

// Scenario: Query token
// Scenario: Report holds the placeholder
func TestPlaceholdersInURLsAreSwapped(t *testing.T) {
	env := newSecretEnv(t, longValue)
	_, _, err := env.get("/repos/"+env.placeholder+"?access_token="+env.placeholder, nil)
	require.NoError(t, err)
	assert.Equal(t, "/repos/"+longValue+"?access_token="+longValue, env.dest.last().uri)
	report := env.lastReport()
	assert.Contains(t, report.URL, env.placeholder)
	assert.NotContains(t, report.URL, longValue)
	assert.Equal(t, []string{"token"}, report.SecretsUsed)
}

// Scenario: Value needing escaping
func TestValuesAreEscapedForTheirPartOfTheURL(t *testing.T) {
	env := newSecretEnv(t, "a/b&c")
	_, _, err := env.get("/p/"+env.placeholder+"/x?token="+env.placeholder, nil)
	require.NoError(t, err)
	assert.Equal(t, "/p/a%2Fb&c/x?token=a%2Fb%26c", env.dest.last().uri)
}

// Scenario: Placeholder to another host
// Scenario: Placeholder in a URL to another host
func TestPlaceholdersAreRefusedElsewhere(t *testing.T) {
	env := newSecretEnv(t, longValue)
	evil := &destination{}
	evilPort := env.server(evil, true)
	for _, path := range []string{"/", "/?token=" + env.placeholder} {
		header := http.Header{}
		if path == "/" {
			header.Set("Authorization", "Bearer "+env.placeholder)
		}
		_, _, err := env.send(env.session, http.MethodGet, SchemeHTTPS, "evil.example.org", evilPort, path, header, "")
		var sendErr *SendError
		require.ErrorAs(t, err, &sendErr)
		assert.Equal(t, http.StatusForbidden, sendErr.Status)
		assert.Equal(t, fmt.Sprintf("secret token may not be sent to evil.example.org:%d", evilPort), sendErr.Reason)
		assert.Equal(t, DecisionDenied, env.lastReport().Decision)
	}
	assert.Zero(t, evil.count(), "evil.example.org receives nothing")
}

// Scenario: Placeholder over plain HTTP
func TestPlaceholdersAreRefusedOverPlainHTTPToPublicAddresses(t *testing.T) {
	env := newSecretEnv(t, longValue)
	port := env.server(env.dest, false)
	_, _, err := env.send(env.session, http.MethodGet, SchemeHTTP, "api.example.com", port, "/",
		headers("Authorization", "Bearer "+env.placeholder), "")
	var sendErr *SendError
	require.ErrorAs(t, err, &sendErr)
	assert.Equal(t, http.StatusForbidden, sendErr.Status)
	assert.Contains(t, sendErr.Reason, "over https")
}

// Scenario: Echoed in a header
// Scenario: Echoed in a redirect
func TestSecretsInResponseHeadersAreScrubbed(t *testing.T) {
	env := newSecretEnv(t, "a/b&c-value")
	env.dest.respond = func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Token", "a/b&c-value")
		w.Header().Set("Location", "https://api.example.com/cb?token=a%2Fb%26c-value")
		w.WriteHeader(http.StatusFound)
	}
	resp, _, err := env.get("/", nil)
	require.NoError(t, err)
	assert.Equal(t, env.placeholder, resp.Header.Get("X-Token"))
	assert.Equal(t, "https://api.example.com/cb?token="+env.placeholder, resp.Header.Get("Location"))

	header := headers("X-Short", "abc")
	assert.Zero(t, scrubHeader(header, []replacement{{"abc", "nope"}}), "values too short to leak aren't scrubbed")
}

// Scenario: Token exchange
func TestPlaceholdersInRequestBodiesAreSwapped(t *testing.T) {
	env := newSecretEnv(t, longValue)
	_, _, err := env.post(headers("Content-Type", "application/json"), `{"token":"`+env.placeholder+`"}`)
	require.NoError(t, err)
	assert.Equal(t, `{"token":"`+longValue+`"}`, string(env.dest.last().body))
	assert.Equal(t, []string{"token"}, env.lastReport().SecretsUsed)

	// Bodies to other hosts are passed on untouched.
	other := &destination{}
	otherPort := env.server(other, true)
	_, _, err = env.send(env.session, http.MethodPost, SchemeHTTPS, "other.example.org", otherPort, "/", nil,
		"x "+env.placeholder)
	require.NoError(t, err)
	assert.Equal(t, "x "+env.placeholder, string(other.last().body))
}

// Scenario: Body over plain HTTP
func TestPlaceholdersInBodiesAreNotSwappedOverPlainHTTPToPublicAddresses(t *testing.T) {
	env := newSecretEnv(t, longValue)
	port := env.server(env.dest, false)
	_, _, err := env.send(env.session, http.MethodPost, SchemeHTTP, "api.example.com", port, "/", nil,
		`{"token":"`+env.placeholder+`"}`)
	require.NoError(t, err)
	assert.Equal(t, `{"token":"`+env.placeholder+`"}`, string(env.dest.last().body))
	assert.Empty(t, env.lastReport().SecretsUsed)
}

func gzipped(text string) string {
	var buf bytes.Buffer
	writer := gzip.NewWriter(&buf)
	_, _ = writer.Write([]byte(text))
	_ = writer.Close()
	return buf.String()
}

func gunzipped(t *testing.T, data []byte) string {
	t.Helper()
	reader := must(gzip.NewReader(bytes.NewReader(data)))
	return string(must(io.ReadAll(reader)))
}

// Scenario: Gzipped body
func TestPlaceholdersInCompressedRequestBodiesAreSwapped(t *testing.T) {
	env := newSecretEnv(t, longValue)
	_, _, err := env.post(headers("Content-Encoding", "gzip"), gzipped("a "+env.placeholder+" b"))
	require.NoError(t, err)
	got := env.dest.last()
	assert.Equal(t, "gzip", got.header.Get("Content-Encoding"))
	assert.Equal(t, "a "+longValue+" b", gunzipped(t, got.body))
}

// Scenario: Base64 in a body (request)
func TestEncodedPlaceholdersInRequestBodiesAreLeftAlone(t *testing.T) {
	env := newSecretEnv(t, longValue)
	body := base64.StdEncoding.EncodeToString([]byte("user:" + env.placeholder))
	_, _, err := env.post(nil, body)
	require.NoError(t, err)
	assert.Equal(t, body, string(env.dest.last().body))
}

// Scenario: Same length placeholder
// Scenario: Different length placeholder
func TestRequestBodyLengthsStayCorrect(t *testing.T) {
	same := newSecretEnv(t, strings.Repeat("v", 100))
	body := strings.Repeat("x", 100-len(same.placeholder)) + same.placeholder
	_, _, err := same.post(nil, body)
	require.NoError(t, err)
	assert.Equal(t, int64(100), same.dest.last().contentLength)
	assert.Equal(t, strings.Repeat("x", 100-len(same.placeholder))+same.value, string(same.dest.last().body))

	short := newSecretEnv(t, "12345678")
	_, _, err = short.post(nil, "x "+short.placeholder)
	require.NoError(t, err)
	assert.Equal(t, int64(-1), short.dest.last().contentLength, "sent without a Content-Length")
	assert.Equal(t, "x 12345678", string(short.dest.last().body))
}

// Scenario: Echoed in an error
func TestSecretsInResponseBodiesAreScrubbed(t *testing.T) {
	env := newSecretEnv(t, longValue)
	env.dest.respond = func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(`{"error":"bad token `+longValue+`"}`)))
		_, _ = io.WriteString(w, `{"error":"bad token `+longValue+`"}`)
	}
	resp, body, err := env.get("/", nil)
	require.NoError(t, err)
	assert.Equal(t, `{"error":"bad token `+env.placeholder+`"}`, body)
	assert.Equal(t, int64(-1), resp.ContentLength, "sent without a Content-Length")
	assert.Empty(t, resp.Header.Get("Content-Length"))
}

// Scenario: Base64 in a body (response)
// Scenario: JSON escaped
func TestEncodedSecretsInResponseBodiesAreScrubbed(t *testing.T) {
	value := `quote"d<value>/0123456789`
	env := newSecretEnv(t, value)
	var echoed string
	for prefix := range 3 {
		lead := strings.Repeat("x", prefix+1) + ":"
		echoed += base64.StdEncoding.EncodeToString([]byte(lead+value)) + " "
		echoed += base64.URLEncoding.EncodeToString([]byte(lead+value)) + " "
	}
	echoed += string(must(json.Marshal(map[string]string{"v": value}))) + " "
	var noHTML bytes.Buffer
	encoder := json.NewEncoder(&noHTML)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
	echoed += noHTML.String() + " " + strings.ReplaceAll(value, "/", "%2F")
	env.dest.respond = func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, echoed) }

	_, body, err := env.get("/", nil)
	require.NoError(t, err)
	for _, encoding := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding} {
		for align := range 3 {
			core := base64Core(encoding, value, align)
			require.NotEmpty(t, core)
			assert.NotContains(t, body, core, "alignment %d", align)
		}
	}
	assert.NotContains(t, body, jsonEscape(value, true))
	assert.NotContains(t, body, jsonEscape(value, false))
	assert.NotContains(t, body, value)
	assert.Contains(t, body, env.placeholder)
}

func compress(t *testing.T, encoding, text string) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := must(encode(&buf, encoding))
	_, err := writer.Write([]byte(text))
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	return buf.Bytes()
}

// Scenario: Brotli response
func TestCompressedResponsesAreDecodedAndScrubbed(t *testing.T) {
	for _, encoding := range []string{"gzip", "deflate", "br", "zstd"} {
		t.Run(encoding, func(t *testing.T) {
			env := newSecretEnv(t, longValue)
			env.dest.respond = func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Encoding", encoding)
				_, _ = w.Write(compress(t, encoding, "echo "+longValue))
			}
			resp, body, err := env.get("/", headers("Accept-Encoding", "gzip, x-custom"))
			require.NoError(t, err)
			assert.Equal(t, "echo "+env.placeholder, body)
			assert.Empty(t, resp.Header.Get("Content-Encoding"))
			assert.Equal(t, acceptEncoding, env.dest.last().header.Get("Accept-Encoding"))
		})
	}
}

// Scenario: Unknown encoding
func TestUnknownResponseEncodingsAreABadGateway(t *testing.T) {
	env := newSecretEnv(t, longValue)
	env.dest.respond = func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Encoding", "x-custom")
		_, _ = io.WriteString(w, "whatever")
	}
	_, _, err := env.get("/", nil)
	var sendErr *SendError
	require.ErrorAs(t, err, &sendErr)
	assert.Equal(t, http.StatusBadGateway, sendErr.Status)
	assert.Equal(t, DecisionError, env.lastReport().Decision)
}

func TestAResponseToAHeadIsNotDecoded(t *testing.T) {
	env := newSecretEnv(t, longValue)
	env.dest.respond = func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("Content-Encoding", "gzip") }
	resp, body, err := env.send(env.session, http.MethodHead, SchemeHTTPS, "api.example.com", env.port, "/", nil, "")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Empty(t, body)
}
