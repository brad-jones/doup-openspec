module github.com/brad-jones/doup-openspec/projects/doup_plugins/ecosystem/doup/tests

go 1.27.5

replace github.com/brad-jones/doup-openspec/projects/doup_plugin => ../../../../doup_plugin

replace github.com/brad-jones/doup-openspec/projects/doup_jsonrpc => ../../../../doup_jsonrpc

require (
	github.com/brad-jones/doup-openspec/projects/doup_plugin v0.0.0-00010101000000-000000000000
	github.com/google/go-containerregistry v0.22.1
	github.com/stretchr/testify v1.12.1
)

require (
	github.com/brad-jones/doup-openspec/projects/doup_jsonrpc v0.0.0-00010101000000-000000000000 // indirect
	github.com/docker/cli v29.7.2+incompatible // indirect
	github.com/docker/docker-credential-helpers v0.9.3 // indirect
	github.com/klauspost/compress v1.21.0 // indirect
	github.com/opencontainers/go-digest v1.0.0 // indirect
	github.com/opencontainers/image-spec v1.1.1 // indirect
	github.com/sirupsen/logrus v1.9.4 // indirect
	github.com/sourcegraph/jsonrpc2 v0.2.5 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	gotest.tools/v3 v3.5.2 // indirect
)
