module github.com/brad-jones/doup-openspec/projects/doup_plugins/notes/github/tests

go 1.27.5

replace github.com/brad-jones/doup-openspec/projects/doup_plugin => ../../../../doup_plugin

replace github.com/brad-jones/doup-openspec/projects/doup_jsonrpc => ../../../../doup_jsonrpc

require (
	github.com/brad-jones/doup-openspec/projects/doup_plugin v0.0.0-00010101000000-000000000000
	github.com/stretchr/testify v1.12.1
)

require (
	github.com/brad-jones/doup-openspec/projects/doup_jsonrpc v0.0.0-00010101000000-000000000000 // indirect
	github.com/sourcegraph/jsonrpc2 v0.2.5 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
)
