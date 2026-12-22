module github.com/brad-jones/doup-openspec/projects/doup_plugins/ecosystem/javascript/tests

go 1.27.5

replace github.com/brad-jones/doup-openspec/projects/doup_host => ../../../../doup_host

replace github.com/brad-jones/doup-openspec/projects/doup_plugin => ../../../../doup_plugin

replace github.com/brad-jones/doup-openspec/projects/doup_proxy => ../../../../doup_proxy

replace github.com/brad-jones/doup-openspec/projects/doup_sandbox => ../../../../doup_sandbox

replace github.com/brad-jones/doup-openspec/projects/doup_netrule => ../../../../doup_netrule

replace github.com/brad-jones/doup-openspec/projects/doup_openrpc => ../../../../doup_openrpc

replace github.com/brad-jones/doup-openspec/projects/doup_jsonrpc => ../../../../doup_jsonrpc

replace github.com/brad-jones/doup-openspec/projects/doup_config => ../../../../doup_config

require (
	github.com/brad-jones/doup-openspec/projects/doup_plugin v0.0.0
	github.com/stretchr/testify v1.12.1
)

require (
	github.com/brad-jones/doup-openspec/projects/doup_jsonrpc v0.0.0 // indirect
	github.com/sourcegraph/jsonrpc2 v0.2.5 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
)
