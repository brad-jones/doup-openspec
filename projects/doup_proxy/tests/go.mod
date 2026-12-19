module github.com/brad-jones/doup-openspec/projects/doup_proxy/tests

go 1.27.5

require (
	github.com/brad-jones/doup-openspec/projects/doup_bindgen v0.0.0
	github.com/brad-jones/doup-openspec/projects/doup_proxy v0.0.0-00010101000000-000000000000
	github.com/stretchr/testify v1.12.1
)

require (
	github.com/andybalholm/brotli v1.3.0 // indirect
	github.com/aws/aws-sdk-go-v2 v1.51.1 // indirect
	github.com/aws/smithy-go v1.31.2 // indirect
	github.com/brad-jones/doup-openspec/projects/doup_jsonrpc v0.0.0 // indirect
	github.com/brad-jones/doup-openspec/projects/doup_netrule v0.0.0 // indirect
	github.com/brad-jones/doup-openspec/projects/doup_openrpc v0.0.0 // indirect
	github.com/elazarl/goproxy v1.9.5 // indirect
	github.com/hashicorp/golang-lru/v2 v2.0.7 // indirect
	github.com/klauspost/compress v1.21.0 // indirect
	github.com/pquerna/cachecontrol v0.2.0 // indirect
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.3 // indirect
	github.com/sourcegraph/jsonrpc2 v0.2.5 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	go.yaml.in/yaml/v4 v4.0.0 // indirect
	golang.org/x/crypto v0.61.0 // indirect
	golang.org/x/crypto/x509roots/fallback v0.0.0-20261216131220-24b868333c62 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)

replace github.com/brad-jones/doup-openspec/projects/doup_proxy => ..

replace github.com/brad-jones/doup-openspec/projects/doup_jsonrpc => ../../doup_jsonrpc

replace github.com/brad-jones/doup-openspec/projects/doup_netrule => ../../doup_netrule

replace github.com/brad-jones/doup-openspec/projects/doup_bindgen => ../../doup_bindgen

replace github.com/brad-jones/doup-openspec/projects/doup_openrpc => ../../doup_openrpc
