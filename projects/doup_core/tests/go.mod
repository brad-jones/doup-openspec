module github.com/brad-jones/doup-openspec/projects/doup_core/tests

go 1.27.5

replace github.com/brad-jones/doup-openspec/projects/doup_config => ../../doup_config

replace github.com/brad-jones/doup-openspec/projects/doup_git => ../../doup_git

replace github.com/brad-jones/doup-openspec/projects/doup_host => ../../doup_host

replace github.com/brad-jones/doup-openspec/projects/doup_jsonrpc => ../../doup_jsonrpc

replace github.com/brad-jones/doup-openspec/projects/doup_netrule => ../../doup_netrule

replace github.com/brad-jones/doup-openspec/projects/doup_openrpc => ../../doup_openrpc

replace github.com/brad-jones/doup-openspec/projects/doup_plugin => ../../doup_plugin

replace github.com/brad-jones/doup-openspec/projects/doup_proxy => ../../doup_proxy

replace github.com/brad-jones/doup-openspec/projects/doup_registry => ../../doup_registry

replace github.com/brad-jones/doup-openspec/projects/doup_sandbox => ../../doup_sandbox

replace github.com/brad-jones/doup-openspec/projects/doup_core => ..

require (
	github.com/brad-jones/doup-openspec/projects/doup_config v0.0.0-00010101000000-000000000000
	github.com/brad-jones/doup-openspec/projects/doup_core v0.0.0-00010101000000-000000000000
	github.com/brad-jones/doup-openspec/projects/doup_git v0.0.0-00010101000000-000000000000
	github.com/brad-jones/doup-openspec/projects/doup_host v0.0.0-00010101000000-000000000000
	github.com/brad-jones/doup-openspec/projects/doup_plugin v0.0.0-00010101000000-000000000000
	github.com/brad-jones/doup-openspec/projects/doup_sandbox v0.0.0-00010101000000-000000000000
	github.com/containerd/errdefs v1.0.0
	github.com/stretchr/testify v1.12.1
	go.opentelemetry.io/otel v1.48.0
	go.opentelemetry.io/otel/sdk v1.48.0
)

require (
	al.essio.dev/pkg/shellescape v1.6.1 // indirect
	github.com/Masterminds/semver/v3 v3.5.0 // indirect
	github.com/Microsoft/go-winio v0.6.4 // indirect
	github.com/andybalholm/brotli v1.3.0 // indirect
	github.com/aws/aws-sdk-go-v2 v1.51.2 // indirect
	github.com/aws/smithy-go v1.32.0 // indirect
	github.com/brad-jones/doup-openspec/projects/doup_jsonrpc v0.0.0 // indirect
	github.com/brad-jones/doup-openspec/projects/doup_netrule v0.0.0 // indirect
	github.com/brad-jones/doup-openspec/projects/doup_openrpc v0.0.0-00010101000000-000000000000 // indirect
	github.com/brad-jones/doup-openspec/projects/doup_proxy v0.0.0-00010101000000-000000000000 // indirect
	github.com/brad-jones/doup-openspec/projects/doup_registry v0.0.0-00010101000000-000000000000 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/charmbracelet/x/ansi v0.12.2 // indirect
	github.com/clipperhouse/displaywidth v0.11.0 // indirect
	github.com/clipperhouse/uax29/v2 v2.7.0 // indirect
	github.com/containerd/errdefs/pkg v0.3.0 // indirect
	github.com/distribution/reference v0.6.0 // indirect
	github.com/docker/cli v29.7.2+incompatible // indirect
	github.com/docker/docker-credential-helpers v0.9.3 // indirect
	github.com/docker/go-connections v0.8.2 // indirect
	github.com/docker/go-sdk/config v0.1.0-alpha014 // indirect
	github.com/docker/go-sdk/context v0.1.0-alpha014 // indirect
	github.com/docker/go-units v0.5.0 // indirect
	github.com/elazarl/goproxy v1.9.5 // indirect
	github.com/felixge/httpsnoop v1.0.4 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/google/go-containerregistry v0.22.1 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/hashicorp/golang-lru/v2 v2.0.7 // indirect
	github.com/klauspost/compress v1.21.0 // indirect
	github.com/lucasb-eyer/go-colorful v1.5.0 // indirect
	github.com/mattn/go-runewidth v0.0.34 // indirect
	github.com/moby/docker-image-spec v1.3.1 // indirect
	github.com/moby/moby/api v1.57.1 // indirect
	github.com/moby/moby/client v0.6.4 // indirect
	github.com/opencontainers/go-digest v1.0.0 // indirect
	github.com/opencontainers/image-spec v1.1.1 // indirect
	github.com/pelletier/go-toml/v2 v2.4.3 // indirect
	github.com/pquerna/cachecontrol v0.2.0 // indirect
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.3 // indirect
	github.com/sirupsen/logrus v1.10.2 // indirect
	github.com/sourcegraph/jsonrpc2 v0.2.5 // indirect
	github.com/yuin/goldmark/v2 v2.2.1 // indirect
	go.opentelemetry.io/auto/sdk v1.2.2 // indirect
	go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp v0.61.0 // indirect
	go.opentelemetry.io/otel/log v1.48.0 // indirect
	go.opentelemetry.io/otel/metric v1.48.0 // indirect
	go.opentelemetry.io/otel/trace v1.48.0 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	go.yaml.in/yaml/v4 v4.0.0 // indirect
	golang.org/x/crypto v0.62.0 // indirect
	golang.org/x/crypto/x509roots/fallback v0.0.0-20261222204925-9fdfd382df7f // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)
