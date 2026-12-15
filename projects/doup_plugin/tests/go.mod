module github.com/brad-jones/doup-openspec/projects/doup_plugin/tests

go 1.27.5

replace github.com/brad-jones/doup-openspec/projects/doup_plugin => ..

replace github.com/brad-jones/doup-openspec/projects/doup_jsonrpc => ../../doup_jsonrpc

replace github.com/brad-jones/doup-openspec/projects/doup_bindgen => ../../doup_bindgen

replace github.com/brad-jones/doup-openspec/projects/doup_openrpc => ../../doup_openrpc

require (
	github.com/brad-jones/doup-openspec/projects/doup_bindgen v0.0.0-00010101000000-000000000000
	github.com/brad-jones/doup-openspec/projects/doup_jsonrpc v0.0.0-00010101000000-000000000000
	github.com/brad-jones/doup-openspec/projects/doup_openrpc v0.0.0
	github.com/brad-jones/doup-openspec/projects/doup_plugin v0.0.0-00010101000000-000000000000
	github.com/stretchr/testify v1.12.1
)

require (
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.3 // indirect
	github.com/sourcegraph/jsonrpc2 v0.2.5 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	go.yaml.in/yaml/v4 v4.0.0 // indirect
	golang.org/x/text v0.14.0 // indirect
)
