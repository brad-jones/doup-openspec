package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func load(t *testing.T, files map[string]string, env map[string]string) *registries {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644))
	}
	r, err := loadRegistries(dir, func(k string) (string, bool) { v, ok := env[k]; return v, ok })
	require.NoError(t, err)
	return r
}

func TestNpmrcScopesAndSpecificity(t *testing.T) {
	r := load(t, map[string]string{".npmrc": "registry=https://a.example/\n@acme:registry=https://b.example/\n"}, nil)
	require.Equal(t, "https://b.example", r.registryFor("@acme/ui"))
	require.Equal(t, "https://a.example", r.registryFor("left-pad"))
	require.Nil(t, registryKey(defaultRegistry))
	require.Equal(t, "https://b.example", *registryKey("https://b.example/"))
}

func TestCredentialsAreScopedToHostAndPath(t *testing.T) {
	r := load(
		t,
		map[string]string{
			".npmrc": "//npm.acme.example/team/:_authToken=${NPM_TOKEN}\n@acme:registry=https://npm.acme.example/team/\n",
		},
		map[string]string{"NPM_TOKEN": "abc", "OTHER": "x"},
	)
	require.Equal(t, "Bearer abc", r.authorization("https://npm.acme.example/team/"))
	require.Equal(t, "Bearer abc", r.authorization("https://npm.acme.example/team/sub"))
	require.Empty(t, r.authorization("https://npm.acme.example/"))
	require.Empty(t, r.authorization("https://registry.npmjs.org"))
	require.Equal(t, map[string]string{"NPM_TOKEN": "abc"}, r.forwardedEnv())
}

func TestUnsetReferenceReadsEmpty(t *testing.T) {
	r := load(t, map[string]string{".npmrc": "//x.example/:_authToken=${MISSING}\n"}, nil)
	require.Empty(t, r.authorization("https://x.example"))
	require.Empty(t, r.forwardedEnv())
}

func TestBunfigAndYarnrcWinOverNpmrc(t *testing.T) {
	r := load(t, map[string]string{
		".npmrc":      "@acme:registry=https://old.example/\n",
		"bunfig.toml": "[install.scopes]\n\"@acme\" = { url = \"https://npm.acme.example/\", token = \"$TOK\" }\n",
	}, map[string]string{"TOK": "abc"})
	require.Equal(t, "https://npm.acme.example", r.registryFor("@acme/ui"))
	require.Equal(t, "Bearer abc", r.authorizationFor("@acme/ui", "https://npm.acme.example"))
	y := load(
		t,
		map[string]string{
			".yarnrc.yml": "npmScopes:\n  acme:\n    npmRegistryServer: \"https://y.example\"\n    npmAuthToken: ${T}\n",
		},
		map[string]string{"T": "t"},
	)
	require.Equal(t, "https://y.example", y.registryFor("@acme/x"))
	require.Equal(t, "Bearer t", y.authorizationFor("@acme/x", "https://y.example"))
}

func TestBasicCredentials(t *testing.T) {
	r := load(t, map[string]string{".npmrc": "//x.example/:username=bob\n//x.example/:_password=c2VjcmV0\n"}, nil)
	require.Equal(t, "Basic Ym9iOnNlY3JldA==", r.authorization("https://x.example"))
}

func TestBunScopesOfOneRegistryKeepTheirOwnCredentials(t *testing.T) {
	r := load(
		t,
		map[string]string{
			"bunfig.toml": "[install.scopes]\n\"@a\" = { url = \"https://npm.example/\", token = \"ta\" }\n\"@b\" = { url = \"https://npm.example/\", token = \"tb\" }\n",
		},
		nil,
	)
	for i := 0; i < 20; i++ {
		require.Equal(t, "Bearer ta", r.authorizationFor("@a/x", "https://npm.example"))
		require.Equal(t, "Bearer tb", r.authorizationFor("@b/x", "https://npm.example"))
	}
}

func TestScopeCredentialsStayWithTheirRegistry(t *testing.T) {
	r := load(t, map[string]string{
		"bunfig.toml": "[install.scopes]\n\"@a\" = { url = \"https://old.example/\", token = \"secret\" }\n",
		".yarnrc.yml": "npmScopes:\n  a:\n    npmRegistryServer: https://new.example\n",
	}, nil)
	require.Equal(t, "https://new.example", r.registryFor("@a/x"))
	require.Empty(t, r.authorizationFor("@a/x", "https://new.example"))
	require.Equal(t, "Bearer secret", r.authorizationFor("@a/x", "https://old.example"))
}

func TestYarnScopesOfOneRegistryKeepTheirOwnCredentials(t *testing.T) {
	r := load(
		t,
		map[string]string{
			".yarnrc.yml": "npmScopes:\n  a:\n    npmRegistryServer: https://npm.example\n    npmAuthToken: ta\n  b:\n    npmRegistryServer: https://npm.example\n    npmAuthToken: tb\n",
		},
		nil,
	)
	for i := 0; i < 20; i++ {
		require.Equal(t, "Bearer ta", r.authorizationFor("@a/x", "https://npm.example"))
		require.Equal(t, "Bearer tb", r.authorizationFor("@b/x", "https://npm.example"))
	}
}

func TestYarnrcCredentialsWithoutAServer(t *testing.T) {
	r := load(t, map[string]string{
		".yarnrc.yml": "npmAuthIdent: ${IDENT}\nnpmScopes:\n  acme:\n    npmAuthToken: ${T}\n",
		".npmrc":      "@acme:registry=https://npm.acme.example/\n",
	}, map[string]string{"IDENT": "bob:pw", "T": "tok"})
	require.Equal(t, "Basic Ym9iOnB3", r.authorization(defaultRegistry))
	require.Equal(t, map[string]string{"IDENT": "bob:pw", "T": "tok"}, r.forwardedEnv())
	// A scope's token without a server is for the registry the scope already has.
	require.Equal(t, "https://npm.acme.example", r.registryFor("@acme/x"))
	require.Equal(t, "Bearer tok", r.authorizationFor("@acme/x", "https://npm.acme.example"))
}
