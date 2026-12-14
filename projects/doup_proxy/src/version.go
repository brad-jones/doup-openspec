package src

// Version is the proxy's version, which is also the tag of its image. Set at build time with
// `-ldflags "-X github.com/brad-jones/doup-openspec/projects/doup_proxy/src.Version=..."`.
var Version = "0.0.0-dev"

// DefaultPort is the port the proxy listens on, on every address.
const DefaultPort uint16 = 3128
