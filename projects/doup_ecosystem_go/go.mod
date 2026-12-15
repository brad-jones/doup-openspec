module github.com/brad-jones/doup-openspec/projects/doup_ecosystem_go

go 1.27.5

replace github.com/brad-jones/doup-openspec/projects/doup_plugin => ../doup_plugin

replace github.com/brad-jones/doup-openspec/projects/doup_jsonrpc => ../doup_jsonrpc

require (
	github.com/brad-jones/doup-openspec/projects/doup_jsonrpc v0.0.0-00010101000000-000000000000
	github.com/brad-jones/doup-openspec/projects/doup_plugin v0.0.0
	github.com/distribution/reference v0.6.0
	github.com/google/go-github/v93 v93.0.0
	github.com/stretchr/testify v1.12.1
	golang.org/x/crypto/x509roots/fallback v0.0.0-20261211175646-6ecee1051c3c
	golang.org/x/mod v0.44.0
	golang.org/x/net v0.65.0
)

require (
	github.com/google/go-querystring v1.2.0 // indirect
	github.com/opencontainers/go-digest v1.0.0 // indirect
	github.com/sourcegraph/jsonrpc2 v0.2.5 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
)
