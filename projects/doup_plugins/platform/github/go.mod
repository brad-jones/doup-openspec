module github.com/brad-jones/doup-openspec/projects/doup_plugins/platform/github

go 1.27.5

replace github.com/brad-jones/doup-openspec/projects/doup_plugin => ../../../doup_plugin

replace github.com/brad-jones/doup-openspec/projects/doup_jsonrpc => ../../../doup_jsonrpc

require (
	github.com/brad-jones/doup-openspec/projects/doup_jsonrpc v0.0.0-00010101000000-000000000000
	github.com/brad-jones/doup-openspec/projects/doup_plugin v0.0.0-00010101000000-000000000000
	github.com/google/go-github/v94 v94.0.0
	github.com/stretchr/testify v1.12.1
	golang.org/x/crypto/x509roots/fallback v0.0.0-20261222204925-9fdfd382df7f
	golang.org/x/sync v0.25.0
)

require (
	github.com/google/go-querystring v1.2.0 // indirect
	github.com/sourcegraph/jsonrpc2 v0.2.5 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/oauth2 v0.38.0 // indirect
)
