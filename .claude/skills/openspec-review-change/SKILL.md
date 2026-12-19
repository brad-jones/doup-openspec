---
name: openspec-review-change
description: Review an OpenSpec change's plan before implementation starts, as an adversarial reviewer with none of the context it was written in. Use when the user wants a change challenged, checked for gaps, or confirmed to be self-contained before applying it. Also use when the user says "openspec review" or "opsx review". Never edits artifacts or code itself; agreed revisions go through openspec-update-change.
allowed-tools: Bash(openspec:*)
license: MIT
compatibility: Requires openspec CLI.
metadata:
  author: openspec
  version: "1.0"
---

Review a change's plan before any code is written. Read it as an adversarial reviewer who was not there when it was
drafted: if something is not in the artifacts, the plan does not say it. Ask the user what only they can answer, propose
revisions, and hand the agreed revisions to `openspec-update-change`. Never edit artifacts or code yourself.

**Store selection:** If the user names a store (a store is a standalone OpenSpec repo registered on this machine) or the
work lives in one, run `openspec store list --json` to discover registered store ids, then pass `--store <id>` on the
commands that read or write specs and changes (`new change`, `status`, `instructions`, `lifecycle actions`, `list`,
`show`, `validate`, `archive`, `doctor`, `context`, `schemas`, `view`). Once selected, treat `--store <id>` as sticky
for the rest of the workflow. Every unscoped example of those commands below is shorthand: before running it, append the
flag. For example, run `openspec status --change "<name>" --json --store "<id>"`, not the unscoped form shown below.
Other commands do not take the flag. Hints printed by commands already carry the flag; keep it on follow-ups. Without a
store, commands act on the nearest local `openspec/` root.

**Project check:** These steps expect a project that already uses OpenSpec. Before the first step that writes anything
(`new change`, `archive`, `sync specs`, or authoring an artifact file), confirm the project has a root: run `openspec
list --json` (with `--store <id>` when a store is selected). Read the JSON even if the command exits non-zero.

If an OpenSpec JSON error has `recovery: agent`, follow its `fix`, tell the user what you did, and retry the failed
command. If recovery fails or requires permissions you don't have, stop and report the error. If `recovery: user`, stop
and show the user the error and its fix.

If `root` is an object, continue. If `"root": null`, check the status before assuming the project is uninitialized.
Commands such as `openspec new change` can create a root as a side effect.

If `"root": null` and a `status` error message starts with `Declared in` or `Invalid store declaration in` and names
this project's `openspec/config.yaml` (or `config.yml`), the project uses OpenSpec but its declared store cannot be
resolved. Stop before writing and show the user that error's `message` and `fix`. Do not follow the branches below.

Otherwise, with no root, what happens next depends on how this workflow was reached:

- **Auto-selected**: you chose this workflow yourself, without the user naming OpenSpec, naming this skill, or invoking
  this skill by name. Stop using OpenSpec and answer the request normally, as you would with no OpenSpec installed. Do
  not ask them to set anything up and do not mention OpenSpec setup.
- **Explicit OpenSpec request**: the user named OpenSpec, named this skill, or invoked this skill by name. Stop before
  writing and ask how to proceed: set this project up (`openspec init`), target a store they already have (`--store
  <id>`), or continue without OpenSpec for this request. Wait for their answer.

In both branches, never create the root as a side effect: do not run `openspec init` until the user asks for it, do not
hand-create `openspec/` files, and do not let a command create it.

**Input**: Optionally specify a change name. If omitted, check if it can be inferred from conversation context. If vague
or ambiguous you MUST prompt for available changes.

**Steps**

1. **Select the change**

   If a name is provided, use it. Otherwise:
   - Infer from conversation context if the user mentioned a change
   - Auto-select if only one active change exists
   - If ambiguous, run `openspec list --json` to get available changes sorted by most recently modified, and ask the
     user to select one

   When prompting, present the top 3-4 most recently modified changes as options, showing:
   - Change name
   - Status (e.g., "0/5 tasks", "complete", "no tasks")
   - How recently it was modified (from `lastModified` field)

   Mark the most recently modified change with no completed tasks as "(Recommended)", since review belongs before
   implementation.

   Always announce: "Using change: <name>" and how to override (e.g., `openspec-review-change <other>`).

2. **Start cold**

   The review tests whether the plan stands on its own. That only works with fresh eyes.
   - Judge the change only by its artifacts, the project's specs, the codebase, and the documents the artifacts
     reference. What you know from this conversation, from memory, or from earlier sessions about why the change was
     written is not part of the plan. Do not use it to fill gaps: a gap you can only fill from memory is a finding.
   - If this session drafted or revised the change, say so and recommend running the review in a new session. Continue
     here only if the user asks.

3. **Check status**
   ```bash
   openspec status --change "<name>" --json
   ```
   Parse the JSON to understand current state. The response includes:
   - `schemaName`: The workflow schema being used (e.g., "spec-driven")
   - `artifacts`: Array of artifacts in build order, with their status ("done", "skipped", "ready", "blocked")
   - `isPlanningComplete`: Boolean indicating if all planning artifacts are complete. Older CLI versions expose the same
     value as `isComplete`.
   - `planningHome`, `changeRoot`, and `artifactPaths`: path and scope context. Use these instead of assuming repo-local
     paths.

   The artifact ids and paths come from the active schema - do NOT assume them, and do NOT branch on hardcoded artifact
   names. Custom schemas must work unchanged.

   - If planning is not complete, review the artifacts that exist. Report each missing artifact (status `ready` or
     `blocked`, excluding `skipped`) as a finding - CRITICAL if it is listed in `applyRequires`, otherwise WARNING - and
     name the next ready one. Do not create it.
   - Check whether implementation has started:
     ```bash
     openspec instructions apply --change "<name>" --json
     ```
     If `taskTrackingConfigured` is true and `progress.complete` is greater than 0, tell the user that review is meant
     for before implementation, and that revisions may leave existing code out of step with the plan. Ask whether to
     continue. Ignore `lifecycle` and `lifecycleError` in this response; review does not run Apply lifecycle actions.

4. **Load the plan and the standard it is held to**

   - Read every file in `artifactPaths.<id>.existingOutputPaths`, following the order of the `artifacts` array.
   - For each artifact that exists, get the rules it was written under:
     ```bash
     openspec instructions "<artifact-id>" --change "<name>" --json
     ```
     Its `instruction`, `template`, and `rules` (when present) are the standard to review that artifact against.
     `context` is project background and constraints. Use them to judge the plan; do NOT copy them into findings or
     artifacts.
   - Validate the change's structure:
     ```bash
     openspec validate "<name>" --type change --strict --json
     ```
     Read the JSON even if the command exits non-zero. Each reported issue is a finding.
   - If the schema defines a spec artifact (one whose `artifactPaths.<id>.outputPath` is under `specs/`) and it is not
     skipped, read the deltas in structured form:
     ```bash
     openspec show "<name>" --type change --json --deltas-only
     ```
     - For each MODIFIED, REMOVED, or RENAMED requirement, read the baseline it changes with `openspec show "<spec-id>"
       --type spec`, where `<spec-id>` is the delta's `spec` field, its capability path (e.g., `user-auth` or
       `identity/user-auth`).
     - For ADDED requirements and new capabilities, run `openspec list --specs --json` and check whether an existing
       capability already covers them.
   - From the `openspec list --json` output (reuse it if you already have it), note other active changes whose names or
     capabilities overlap with this one.

5. **Ground the plan in reality**

   Plans describe the system they change. Check those descriptions instead of trusting them.
   - Verify the concrete references the artifacts rely on: file paths, modules, functions, commands, config keys, and
     links to documents. A reference that is missing or wrong is a finding.
   - Verify statements about current behavior against the code and the main specs.
   - Read the documents the artifacts link to, and check that the plan does not contradict them or the project `context`
     and `rules`.
   - Stay proportionate: follow what the plan depends on. Do not audit the whole codebase. When there are too many
     references to check them all, check them in this order: what tasks act on (files, functions, commands to run), then
     claims about current behavior, then supporting links.

6. **Review adversarially**

   Assume the plan has gaps and go looking for them, but report only what you can point to. Review each artifact against
   its own `instruction`, `template`, and `rules`, then review the change as a whole, across these dimensions:

   **Self-containment** - Could someone with only these artifacts and the repository build this change without asking
   its author?
   - Terms, names, or acronyms used but never defined
   - References to things outside the change that are neither linked nor findable ("as discussed", "the usual approach",
     "like last time")
   - Decisions stated without the reasoning an implementer needs to handle a case the plan did not foresee
   - Assumptions about the environment, data, users, or other systems that are never stated
   - Open questions that block a task, left unresolved

   **Intent and scope** (the proposal)
   - One intent you can state in a sentence; if not, suggest splitting the change
   - The "why" justifies the "what", and the "what" solves the stated problem
   - Scope creep: work unrelated to the intent
   - Boundaries left implicit where a reader could reasonably go either way
   - The capabilities and areas the proposal says it affects match what the deltas and tasks touch

   **Requirements** (the delta specs)
   - Each requirement is one observable behavior, stated with SHALL or MUST, that a tester could check without reading
     the code
   - Every requirement has at least one scenario that exercises it, rather than restating it
   - Edge, error, empty, repeated, and permission cases have scenarios - the case nobody wrote down is the most valuable
     catch
   - The delta operation matches the baseline. Flag ADDED for behavior that already exists, MODIFIED for a requirement
     the baseline does not have, MODIFIED that silently drops baseline scenarios, and REMOVED without a reason
   - Implementation detail in a requirement, when the artifact's `instruction` says specs describe behavior
   - Requirements that conflict with one another or with the main specs

   **Design** (when the schema has a design artifact and it exists)
   - Each decision states its rationale and the alternatives considered
   - Decisions are feasible in the actual codebase and fit its existing architecture
   - Risks and trade-offs are named, with mitigations
   - The hard parts the requirements imply are designed, not only the easy ones

   **Tasks** (the implementation checklist)
   - Every requirement and decision is covered by a task, and every task traces back to a requirement, a decision, or
     necessary groundwork
   - Tasks are ordered by dependency: nothing is used before it exists
   - Each task is small enough to finish and check; no single task hides the real decisions ("implement the feature")
   - Scenarios have tasks that test them
   - Nothing reaches outside the approved scope

   **Coherence** - across artifacts
   - Contradictions between artifacts: names, numbers, defaults, behaviors
   - Terminology drift: one thing called by different names
   - Something promised in one artifact and missing from the others

   The dimensions above name the default spec-driven schema's artifacts. With another schema, map each dimension onto
   the artifacts its `artifactPaths` define, judging each by its own `instruction`. Report a dimension no artifact
   covers as **Not applicable**, and never require an artifact the schema does not define or the status reports as
   skipped.

   Assign each finding to the one dimension it fits best. A validation issue or a missing artifact belongs to the
   dimension of the artifact it affects.

   Classify each finding:
   - **CRITICAL**: implementation would build the wrong thing, or could not proceed without asking the author. For
     example: contradictions between artifacts, a stated goal with no requirement, a false claim about the codebase, a
     blocking open question, a validation error.
   - **WARNING**: likely to cause rework or bugs. For example: missing edge-case scenarios, vague requirements,
     untraceable or missing tasks, unstated assumptions.
   - **SUGGESTION**: would make the plan clearer without changing what gets built.
   - **QUESTION**: only the user can resolve it - intent, priorities, or constraints outside the repository. A question
     is not a defect.

   **Review Heuristics**
   - **Evidence**: Cite `file:line` for every finding, and quote the text when it is short. For something missing, cite
     where it should be: the nearest requirement, scenario, task, or section.
   - **False positives**: When uncertain, prefer SUGGESTION over WARNING and WARNING over CRITICAL, or ask a QUESTION
     instead.
   - **Substance**: Don't nitpick wording or style that does not change what gets built.
   - **Honesty**: Don't invent findings to look thorough. If the plan holds up, say so.
   - **Right-size**: A small, low-risk change earns a short review. For a large change, report the highest-impact
     findings first, and say which areas got only a light pass.

7. **Present the review**

   ```markdown
   ## Review: <change-name>

   ### Summary

   | Dimension        | Status                   |
   | ---------------- | ------------------------ |
   | Self-containment | No issues / N finding(s) |
   | Intent and scope | No issues / N finding(s) |
   | Requirements     | No issues / N finding(s) |
   | Design           | No issues / N finding(s) |
   | Tasks            | No issues / N finding(s) |
   | Coherence        | No issues / N finding(s) |
   ```

   In each Status cell, use `Not applicable` for a dimension no artifact covers.

   Then list the findings grouped by CRITICAL, WARNING, and SUGGESTION. Give each one its location, what is wrong, why
   it matters, and a proposed fix. List the QUESTIONs last, numbered, and tell the user you will go through them one at
   a time.

   If there are no findings and no questions, say the plan holds up and skip to step 11.

8. **Clarify with the user**

   Work through the QUESTIONs, and any finding whose fix depends on the user's intent:
   - **One at a time, in dependency order** - Ask about intent and scope first; their answers can make later findings
     moot.
   - **Say why it matters** - Name the finding the question resolves and the decision it unlocks.
   - **Recommend when evidence supports it** - State your preferred answer and why, with alternatives and their
     tradeoffs when useful. Do not invent intent, priorities, or external constraints.
   - **Don't ask what you can check** - Look it up in the artifacts, specs, code, or docs instead.
   - **Revisit after each answer** - Drop findings the answer resolves, and add any it reveals.
   - **Keep a conversational record** - Track confirmed decisions, proposed defaults, and unresolved questions in the
     conversation, not in files. Silence is not acceptance. Let the user skip or defer a question; a deferred question
     stays unresolved.

9. **Propose revisions**

   Turn the findings and answers into a concrete list of revisions, grouped by artifact:

   ```markdown
   ### Proposed revisions

   **<artifact file>**

   1. <what changes, and to what> (resolves: <finding>)
   2. ...
   ```

   - Make each revision specific enough to act on without this conversation: name the section, requirement, scenario, or
     task, and give the new content or the decision to record.
   - Do not write any of it. Ask the user which revisions to make: all, some, or none.
   - Accepting the review or answering questions is not permission to write.
   - If an answer changes the change's _intent_ rather than refining it, do not propose revising this change. Ask for a
     distinct unused name and recommend `openspec new change "<new-change-name>"`.
   - If there are no revisions to propose, skip to step 11.

10. **Hand the agreed revisions to `openspec-update-change`**

    Once the user agrees to one or more revisions, run the `openspec-update-change` workflow for this change, passing
    the agreed revisions and the confirmed decisions behind them as the requested edits. Follow its steps; its
    confirmation step still governs every write. Do not pass revisions the user rejected or deferred.

    If the skill is unavailable, tell the user how to add it using `openspec config profile`, then `openspec update`,
    and stop. Do not edit the artifacts another way.

11. **Re-check and point to the next step (guidance only - NEVER act on it)**

    - If artifacts were revised, re-run `openspec validate "<name>" --type change --strict --json` and re-read the
      revised files. Confirm each agreed revision resolved its finding, and report any that did not.
    - No CRITICAL findings and no unresolved QUESTIONs remain -> the plan is ready to implement. Recommend
      `openspec-apply-change`, in a fresh session.
    - Missing artifacts (status `ready` or `blocked`) -> recommend `openspec-continue-change` for the next ready
      artifact.
    - Otherwise -> list what still blocks implementation.

**Output**

When the review ends, show:

- The change reviewed and its schema
- Findings by severity: found, resolved, and remaining
- Questions answered and deferred
- Revisions applied through `openspec-update-change`, and revisions the user rejected
- A final assessment:
  - No remaining findings or questions: "Plan holds up. Ready to apply."
  - Only warnings or suggestions remain: "No critical issues. N warning(s) and M suggestion(s) noted. Ready to apply."
  - Otherwise: "Not ready to apply: X critical issue(s) and Y unresolved question(s) remain."

**Guardrails**

- Read-only - NEVER edit artifacts, specs, or code yourself. Every artifact write goes through `openspec-update-change`,
  after the user agrees.
- Judge the plan by what is written. Never fill a gap from conversation history or memory; report it.
- Ground every finding in evidence, with a `file:line` reference.
- Ask the user only what they alone can answer, one question at a time.
- Use the artifact ids and paths reported by `openspec status`; never branch on hardcoded artifact names.
- Treat `context` and `rules` from `openspec instructions` as review criteria; never copy them into findings or
  artifacts.
- Do not advance the build frontier: point missing artifacts to `openspec-continue-change` rather than creating them.
- Never start implementing, even when the plan is ready.
