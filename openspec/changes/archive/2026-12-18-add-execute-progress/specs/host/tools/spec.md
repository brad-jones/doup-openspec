# Spec Delta

## ADDED Requirements

### Requirement: A tool's run is reported to its container's starter

The host SHALL be able to report a container's tool runs to whoever started the container: each tool starting, with its
image & command, each line it writes to standard output or error as it is written, & its end, with its exit code or why
it couldn't be run or was killed. Each `host.log` message from the container SHALL be reported too. Everything reported
SHALL have every secret value the host holds for the plugin masked. A tool's output SHALL still be returned to its
plugin unchanged.

#### Scenario: Lines as they are written

- **GIVEN** a container started with a listener for its tools
- **WHEN** its plugin runs a tool that writes a line, sleeps 2 seconds, then writes another & exits with code 0
- **THEN** the listener gets the tool's start, the first line about 2 seconds before the second, then its end with code
  0, & the plugin gets both lines as the tool's output

#### Scenario: Secret in output

- **GIVEN** a direct plugin configured with a real secret, & a container of it started with a listener
- **WHEN** a tool it runs prints the secret
- **THEN** the listener gets the line with the secret masked, & the plugin gets the line unchanged

#### Scenario: Plugin message

- **GIVEN** a container started with a listener for its tools
- **WHEN** its plugin sends `host.log` with the message `rewriting imports`
- **THEN** the listener gets `rewriting imports`

#### Scenario: Tool killed

- **GIVEN** a container started with a listener, running a tool
- **WHEN** the update it was run for ends
- **THEN** the listener gets the tool's end, saying it was killed as its update ended
