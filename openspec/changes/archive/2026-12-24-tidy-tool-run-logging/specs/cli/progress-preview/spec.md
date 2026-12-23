# Spec Delta

## MODIFIED Requirements

### Requirement: Scenarios cover the execute stage

The scenarios SHALL include a run whose execute stage carries out more updates than `concurrency.apply_updates` allows
at once, so some wait their turn. Its plugin SHALL run tools writing many output lines, & log messages, & one tool SHALL
exit non-zero, failing its update.

#### Scenario: Execute

- **WHEN** `doup preview-progress execute` is played in a terminal
- **THEN** the region shows a row per update being carried out with its step, a row below it with its tool & latest
  output line while it applies, & the repo's count of queued actions, & the failed update gets a permanent line with the
  tool's error

#### Scenario: Execute plain

- **WHEN** `doup preview-progress execute --progress plain` is played
- **THEN** each update gets an `action started` record, the failing tool a `tool finished` record at warn naming its
  dir, & no tool that exits with code 0 a `tool finished` record
