module github.com/brad-jones/doup-openspec/projects/doup_bindgen

go 1.27.5

require (
	github.com/brad-jones/doup-openspec/projects/doup_openrpc v0.0.0
	github.com/stretchr/testify v1.12.1
)

require (
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.3 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	go.yaml.in/yaml/v4 v4.0.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)

replace github.com/brad-jones/doup-openspec/projects/doup_openrpc => ../doup_openrpc
