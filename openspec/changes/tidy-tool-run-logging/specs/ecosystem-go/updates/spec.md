# Spec Delta

## ADDED Requirements

### Requirement: A workspace's selection is checked once

When verifying a module update, the plugin SHALL check which version of the target an affected workspace selects once
for that workspace, as every member shares the workspace's selection. It SHALL still check, on its own, the selection of
each affected module that requires the target & resolves without the workspace, & load each member's packages inside the
workspace.

#### Scenario: Workspace of three members

- **GIVEN** a workspace whose 3 members each require `example.org/lib` directly, & no workspace-only links
- **WHEN** updating `example.org/lib` to `v1.3.0`
- **THEN** the workspace's selected version of `example.org/lib` is checked once, each of the 3 modules' own selection
  is checked once on its own, & each member's packages are loaded once on its own & once inside the workspace

#### Scenario: Workspace selects another version

- **GIVEN** a workspace in which a member that doesn't itself declare `example.org/lib` depends on a module that
  requires `example.org/lib v1.4.0`, & another member requires `example.org/lib v1.2.0` directly
- **WHEN** updating `example.org/lib` to `v1.3.0`
- **THEN** it fails with `InvalidWorkspace`, naming the workspace's `go.work`
