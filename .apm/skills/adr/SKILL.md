---
name: adr
description: >-
  Create, accept, reject, deprecate or supersede an Architecture Decision Record (MADR) in docs/decisions. Use when a
  technical decision is made that outlives a single change or spans capabilities, eg a language, library, protocol or
  architecture choice. Also use when an OpenSpec design.md makes such a decision, when the user types "/adr", or asks
  to record, update or list decisions.
---

# Architecture Decision Records

This repo records **why** it is built the way it is as [MADR](https://adr.github.io/madr/) ADRs in `docs/decisions/`.
They complement OpenSpec, see `docs/decisions/0000-record-decisions-with-madr-alongside-openspec.md`.

## Is it an ADR?

Before writing anything, decide where the content belongs:

| Content                                                                | Where it belongs                   |
| ---------------------------------------------------------------------- | ---------------------------------- |
| Observable behavior: inputs, outputs, errors, what users & plugins see | OpenSpec spec (`openspec/specs/`)  |
| A decision that outlives one change or spans capabilities (the "why")  | ADR (`docs/decisions/`)            |
| How a single change is built, that won't matter once it ships          | That change's `design.md`          |
| A question still being thought through                                 | Explore first (`openspec-explore`) |

If it is not an ADR, say so and stop.

## Steps

1. **Read the index.** Read `docs/decisions/README.md`. Check whether an existing ADR already covers the decision. If it
   does, update or supersede it rather than creating a duplicate.

2. **Pick the number & file name.** The next number is the highest existing `NNNN-` prefix plus one, zero padded to 4
   digits. The file name is `NNNN-<short-title-in-kebab-case>.md`, where the title states the decision (eg:
   `0011-store-the-lockfile-as-yaml.md`).

3. **Write the ADR.** Start from `docs/decisions/adr-template.md`:
   - Frontmatter: keep `status`, `date` (today, `YYYY-MM-DD`) & `decision-makers`. Add `tags` that match existing ADRs
     where they fit. Drop the other optional fields unless they have real content.
   - `status` is `proposed` while anything is unconfirmed (say what in `Confirmation` or `More Information`), else
     `accepted`.
   - The title states the decision, not the problem.
   - Fill in Context and Problem Statement, Considered Options & Decision Outcome. Include the optional sections only
     when they have real content. Remove all template comments & placeholders.
   - Record only what was actually decided & why. Do not invent options, drivers or rationale. When unsure, ask the user
     or mark the ADR `proposed`.
   - Link related ADRs with relative links, eg: `[ADR-0002](0002-....md)`.

4. **Supersede, accept, reject or deprecate** (when changing an existing ADR):
   - Superseding: set the old ADR's status to `superseded by ADR-NNNN` & add a link to the new ADR in its More
     Information section. In the new ADR's More Information, write `Supersedes [ADR-XXXX](XXXX-....md).`
   - Accepting, rejecting or deprecating: update `status` & `date`, & record why in More Information.
   - Never delete an ADR or rewrite its decision; supersede it instead. Fixing typos & links is fine.

5. **Update the index.** Add or update the ADR's row in the table in `docs/decisions/README.md`, in number order, with
   its current status. If the ADR settles one of the Open Questions listed there, remove that question.

6. **Link from OpenSpec.** If the decision came from an OpenSpec change, link to the ADR from that change's `design.md`
   rather than restating the decision there.

7. **Format.** Run `pixi run -- dprint fmt docs/decisions/*.md`.
