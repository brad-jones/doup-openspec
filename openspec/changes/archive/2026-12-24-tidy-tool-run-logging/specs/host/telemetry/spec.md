# Spec Delta

## MODIFIED Requirements

### Requirement: Tool output is logged at debug

Every line a tool writes to its standard output or error SHALL be logged at debug level, as it is written, tagged with
the plugin's name, the tool's image, command & working dir, the stream & any attributes the container's starter gave it,
eg: the repo & action it applies an update for. A tool's start & end SHALL be logged at debug too, with the same tags,
the end with its exit code.

#### Scenario: Tool line

- **GIVEN** a container started with the attributes `repo` & `action`
- **WHEN** its plugin runs `go mod tidy`, which writes `go: downloading golang.org/x/mod v0.31.0` to its standard error
- **THEN** the host logs a debug record holding the line, tagged with the plugin, the image, `go mod tidy`, the working
  dir, the standard error stream, & the `repo` & `action`

#### Scenario: Tool end names its dir

- **WHEN** a plugin runs a tool with the working dir `/workspace/lib`, which exits with code 0
- **THEN** the host logs a debug `tool finished` record with a `dir` of `/workspace/lib` & the exit code `0`

#### Scenario: Default dir

- **WHEN** a plugin runs a tool without a working dir
- **THEN** its debug `tool started` & `tool finished` records have a `dir` of `/workspace`
