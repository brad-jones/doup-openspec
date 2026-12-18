## 1. Packaging

- [x] 1.1 In `scripts/release-artifacts.ts` add `installScripts`, `checksumsName` & `releaseAssetNames()` (archives,
      `checksums.txt`, scripts). In `scripts/package.ts` make `packageAll` write `dist/checksums.txt` per D2 & copy the
      scripts. Verify with `scripts/package.test.ts`: lines match `sha256sum` format, cover all 12 archives, sorted.
- [x] 1.2 Use `releaseAssetNames()` in `scripts/release.ts` (`verify` checks they exist, `github` uploads them) &
      `scripts/release-prepare.ts` (artifacts table). Update `release.test.ts` / `release-prepare.test.ts`. Check the
      other consumers of `dist/*` (the smoke tests & `ci-cd.yaml`'s globs) still work with the extra files.

## 2. Install scripts

- [x] 2.1 Write `scripts/install/install.sh` per D3 (executable, `#!/bin/sh`). Verify with shellcheck.
- [x] 2.2 Write `scripts/install/install.ps1` per D3.
- [x] 2.3 Write `scripts/install.test.ts` per D4 covering every scenario of `release/install` that can run on the host
      (the `install.ps1` ones, which need `pwsh`, skipped without it). Verify `pixi run -- bun test
      scripts/install.test.ts`.
- [x] 2.4 Add `shellcheck scripts/install/*.sh` to the `lint` task of `Taskfile.yaml`, next to the workflow linting,
      with a comment that `install.ps1` is only exercised by its test, not linted. Verify `task test` runs
      `scripts/install.test.ts`.

## 3. Docs

- [x] 3.1 Add the one liners, variables & provenance note to `README.md`, noting a checksum comes from the same release
      so only provenance proves where an archive was built. Update `docs/releasing.md` (what a release publishes, &
      checking `checksums.txt`).
- [x] 3.2 Verify `pixi run -- dprint check` passes & ADR-0045 is in the index.
