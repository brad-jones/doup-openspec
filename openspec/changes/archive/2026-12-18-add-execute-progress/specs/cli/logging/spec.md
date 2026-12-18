# Spec Delta

## ADDED Requirements

### Requirement: Exported logs follow the log level

When logs are exported, a record SHALL be exported only when it is at or above the log level, the same records as are
written to standard error. Verbose records, eg: a tool's output at debug, SHALL be exported only when that level was
asked for.

#### Scenario: Default level

- **GIVEN** an OTLP endpoint & no verbosity flags or `DOUP_LOG`
- **WHEN** `doup update` runs a tool that writes output
- **THEN** no record of the tool's output is exported

#### Scenario: Debug

- **GIVEN** an OTLP endpoint
- **WHEN** `doup update -vv` runs a tool that writes output
- **THEN** a debug record of each of its lines is exported
