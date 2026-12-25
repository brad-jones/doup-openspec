module github.com/brad-jones/doup-openspec/projects/doup_plugins/ecosystem/javascript

go 1.27.5

replace github.com/brad-jones/doup-openspec/projects/doup_plugin => ../../../doup_plugin

replace github.com/brad-jones/doup-openspec/projects/doup_jsonrpc => ../../../doup_jsonrpc

require (
	github.com/Masterminds/semver/v3 v3.5.0
	github.com/bmatcuk/doublestar/v4 v4.10.7
	github.com/brad-jones/doup-openspec/projects/doup_jsonrpc v0.0.0-00010101000000-000000000000
	github.com/brad-jones/doup-openspec/projects/doup_plugin v0.0.0
	github.com/distribution/reference v0.6.0
	github.com/pelletier/go-toml/v2 v2.4.3
	github.com/sabhiram/go-gitignore v0.0.0-20210923224102-525f6e181f06
	github.com/stretchr/testify v1.12.1
	github.com/tidwall/gjson v1.22.1
	github.com/tidwall/sjson v1.2.12
	go.yaml.in/yaml/v4 v4.0.0
	golang.org/x/crypto/x509roots/fallback v0.0.0-20261222204925-9fdfd382df7f
)

require (
	github.com/opencontainers/go-digest v1.0.0 // indirect
	github.com/sourcegraph/jsonrpc2 v0.2.5 // indirect
	github.com/tidwall/match v1.2.2 // indirect
	github.com/tidwall/pretty v1.3.2 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
)
