module github.com/brad-jones/doup-openspec/projects/doup_plugins/ecosystem/doup

go 1.27.5

replace github.com/brad-jones/doup-openspec/projects/doup_plugin => ../../../doup_plugin

replace github.com/brad-jones/doup-openspec/projects/doup_jsonrpc => ../../../doup_jsonrpc

replace github.com/brad-jones/doup-openspec/projects/doup_config => ../../../doup_config

replace github.com/brad-jones/doup-openspec/projects/doup_registry => ../../../doup_registry

replace github.com/brad-jones/doup-openspec/projects/doup_netrule => ../../../doup_netrule

require (
	github.com/Masterminds/semver/v3 v3.5.0
	github.com/brad-jones/doup-openspec/projects/doup_config v0.0.0-00010101000000-000000000000
	github.com/brad-jones/doup-openspec/projects/doup_plugin v0.0.0-00010101000000-000000000000
	github.com/brad-jones/doup-openspec/projects/doup_registry v0.0.0-00010101000000-000000000000
	github.com/google/go-containerregistry v0.22.1
	github.com/stretchr/testify v1.12.1
	golang.org/x/crypto/x509roots/fallback v0.0.0-20261222204925-9fdfd382df7f
)

require (
	github.com/brad-jones/doup-openspec/projects/doup_jsonrpc v0.0.0-00010101000000-000000000000 // indirect
	github.com/brad-jones/doup-openspec/projects/doup_netrule v0.0.0 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/distribution/reference v0.6.0 // indirect
	github.com/docker/cli v29.7.2+incompatible // indirect
	github.com/docker/docker-credential-helpers v0.9.3 // indirect
	github.com/docker/go-sdk/config v0.1.0-alpha014 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/klauspost/compress v1.21.0 // indirect
	github.com/moby/moby/api v1.57.1 // indirect
	github.com/opencontainers/go-digest v1.0.0 // indirect
	github.com/opencontainers/image-spec v1.1.1 // indirect
	github.com/pelletier/go-toml/v2 v2.4.3 // indirect
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.3 // indirect
	github.com/sirupsen/logrus v1.9.4 // indirect
	github.com/sourcegraph/jsonrpc2 v0.2.5 // indirect
	go.opentelemetry.io/auto/sdk v1.2.2 // indirect
	go.opentelemetry.io/otel v1.48.0 // indirect
	go.opentelemetry.io/otel/log v1.48.0 // indirect
	go.opentelemetry.io/otel/metric v1.48.0 // indirect
	go.opentelemetry.io/otel/trace v1.48.0 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	go.yaml.in/yaml/v4 v4.0.0 // indirect
	golang.org/x/crypto v0.62.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)
