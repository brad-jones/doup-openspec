# Spec Delta

## MODIFIED Requirements

### Requirement: Tools are reported with their outcome

Each tool a plugin runs while applying an update SHALL be reported starting, with its image, command & working dir, &
finishing, with its exit code or, when it couldn't be run or was killed, why. Both SHALL identify the update's repo &
action, & come while the update is applying.

#### Scenario: Two tools

- **WHEN** a plugin runs `go get` then `go mod tidy` while applying an update
- **THEN** the observer is told of each tool's start & finish, with its image, command, working dir & exit code, in that
  order

#### Scenario: Tool exits non-zero

- **WHEN** a tool exits with code 1
- **THEN** its finish has exit code 1

#### Scenario: Tool image can't be pulled

- **WHEN** a plugin runs a tool whose image can't be pulled
- **THEN** its finish has no exit code & says the image couldn't be pulled
