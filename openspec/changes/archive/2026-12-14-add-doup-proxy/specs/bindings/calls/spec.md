# Spec Delta

## ADDED Requirements

### Requirement: Requests whose result is always null

A request whose result schema only allows `null` SHALL have handlers & calls without a result: a handler SHALL return
only whether it failed, & SHALL be answered with a `null` result when it succeeds. A call SHALL return only an error, &
SHALL succeed on any successful response.

#### Scenario: Closing a session

- **GIVEN** Go bindings generated for an export `sessions.close` whose result schema is `{ type: "null" }`
- **WHEN** the peer calls `sessions.close` & the component's handler succeeds
- **THEN** the handler & the call each return only an `error`, which is `nil`, & the response's result is `null`

#### Scenario: Failing to close a session

- **WHEN** the component's `sessions.close` handler returns an error
- **THEN** the peer's call returns that error, as for any other request
