# Spec Delta

## ADDED Requirements

### Requirement: A process reports when it has finished

A started process SHALL report when it has finished: it has exited, & every line of its output, a last line without a
newline included, has been delivered to its output callback & its stdout has ended.

#### Scenario: Last line delivered

- **GIVEN** a started container that writes `fatal` to its stderr, without a newline, & exits
- **WHEN** the caller waits for it to finish
- **THEN** its output callback has already received `fatal`, & its exit code is known
