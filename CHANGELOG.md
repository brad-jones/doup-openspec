# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [v0.1.10](https://github.com/brad-jones/doup-openspec/compare/v0.1.9...v0.1.10) (2026-12-24)

No user-facing changes in this release.

**Full Changelog**: https://github.com/brad-jones/doup-openspec/compare/v0.1.9...v0.1.10

## [v0.1.9](https://github.com/brad-jones/doup-openspec/compare/v0.1.8...v0.1.9) (2026-12-24)

Related dependency updates can now be proposed together, and repositories can control the rate at which doup opens new pull requests. The release also makes `add`, `remove`, and `lock` reports easier to scan and reduces noise in plain progress logs.

### Added
- Configure `dependency_rules` to group matching updates into one pull request per group and update kind (`next` or `latest`). Rules can match ecosystems, dependency names with `*`/`?` globs, and kinds; the last matching rule wins. For example:
  ```yaml
  dependency_rules:
    - match: { ecosystems: [go], names: ["golang.org/x/*"] }
      group: golang-x
  ```
  Grouped pull requests are applied and committed together, link `next` and `latest` proposals, and work with `doup rebase`. Updates without a matching group continue to get individual pull requests. ([#119](https://github.com/brad-jones/doup-openspec/pull/119))
- Set per-repository pull request limits with `pull_requests.max_open` (default `10`) and `pull_requests.max_new_per_hour` (default `0`, off). For example, `max_open: 5` and `max_new_per_hour: 2` cap concurrent open doup pull requests and new pull requests in each UTC clock hour. Limits defer only new pull requests; existing ones can still be rebuilt or closed, and deferred updates are reported to be picked up on a later run. ([#115](https://github.com/brad-jones/doup-openspec/pull/115))

### Changed
- `doup add`, `doup remove`, and `doup lock` now report changes as concise, one-line entries with the plugin and pin (for example, `✔ Added go@^0.1 (...)`). Routine output no longer lists written files or unchanged lock entries; use `-vv` to see file-write details. ([#118](https://github.com/brad-jones/doup-openspec/pull/118))
- Plain progress no longer emits a record for each successful tool run, and records for failed tools identify their working directory. The Go plugin also checks a workspace's selected target version once per workspace instead of once per member. ([#114](https://github.com/brad-jones/doup-openspec/pull/114))

### Breaking Changes
- Platform plugin authors must implement the new required `listNewPrs` method so doup can count pull requests created during the current UTC hour when an hourly limit is configured. ([#115](https://github.com/brad-jones/doup-openspec/pull/115))

**Full Changelog**: https://github.com/brad-jones/doup-openspec/compare/v0.1.8...v0.1.9

### [v0.1.8](https://github.com/brad-jones/doup-openspec/compare/v0.1.7...97a4ae28c41914013e795daf0c9b3061147c2996) (2026-12-23)

#### Added

* **merge-queue:** have doup rebuild queued doup PRs that conflict (#110) ([97a4ae2](https://github.com/brad-jones/doup-openspec/commit/97a4ae28c41914013e795daf0c9b3061147c2996)), closes [#110](https://github.com/brad-jones/doup-openspec/issues/110)
* add doup rebase to bring one doup pull request up to date (#108) ([d6b09b1](https://github.com/brad-jones/doup-openspec/commit/d6b09b19864d5bf79d103d7ddd4f758079f1c676)), closes [#108](https://github.com/brad-jones/doup-openspec/issues/108)

#### Changed

* **openspec:** archive remove-waiting-ci-jobs & accept ADR-0060 ([e939379](https://github.com/brad-jones/doup-openspec/commit/e9393790a71a137865e56d831aed14a13acc5e2f))
* **merge-queue:** label PRs that will merge with the will-merge label (#107) ([3e95510](https://github.com/brad-jones/doup-openspec/commit/3e95510989771efab6451cb5ee602414144312d8)), closes [#107](https://github.com/brad-jones/doup-openspec/issues/107)
* **doup:** update golang.org/x/sync from v0.22.0 to v0.25.0 ([68e81b0](https://github.com/brad-jones/doup-openspec/commit/68e81b0eb4941dd11d248fd2dfcb567bcb46723c))
* **doup:** update @types/node from 24.19.5 to 26.6.12 ([287a031](https://github.com/brad-jones/doup-openspec/commit/287a031cbff530c39038b5c5dbb8b6301fb08617))
* **doup:** update @ai-sdk/typesafe-ai from 3.0.57 to 3.0.58 ([6b325ae](https://github.com/brad-jones/doup-openspec/commit/6b325aecbf48f91e789eb02b722e3a1dff422da5))
* **doup:** update golang.org/x/crypto/x509roots/fallback from v0.0.0-20261216131220-24b868333c62 to v0.0.0-20261222204925-9fdfd382df7f ([5f0a2e5](https://github.com/brad-jones/doup-openspec/commit/5f0a2e506f09c406cc5542a92e2bc6c76ce9b723))
* **doup:** update @sigstore/oci from 0.7.2 to 0.8.1 ([b1704ce](https://github.com/brad-jones/doup-openspec/commit/b1704ce58cd2f1579953516840f3d0872fae9bbd))
* **doup:** update @ai-sdk/openai-compatible from 3.0.110 to 3.0.111 ([78fc7bf](https://github.com/brad-jones/doup-openspec/commit/78fc7bfe7867b587db3d800c97b93255b24de5f0))
* **doup:** update go.yaml.in/yaml/v3 from v3.0.5 to v3.0.6 ([d34fa54](https://github.com/brad-jones/doup-openspec/commit/d34fa54b640fcf83b1e86fa411eb1dcbc7576d7f))
* **doup:** update github.com/klauspost/compress from v1.19.2 to v1.21.0 ([ef9fe8d](https://github.com/brad-jones/doup-openspec/commit/ef9fe8d38c526188a30868ddd31821ba3c880512))
* **doup:** update github.com/tidwall/gjson from v1.21.3 to v1.22.1 ([1f802b6](https://github.com/brad-jones/doup-openspec/commit/1f802b6f618f6f14a3e80f78643a297238fd6b1b))
* **doup:** update golang.org/x/sys from v0.47.0 to v0.51.0 ([29f0273](https://github.com/brad-jones/doup-openspec/commit/29f02734ec76d2130ad1d10d6c2b0c6fcdd2446f))
* **doup:** update github.com/aws/aws-sdk-go-v2 from v1.51.1 to v1.51.2 ([d6128b0](https://github.com/brad-jones/doup-openspec/commit/d6128b0949252ca88ab8b05a41a00f0c429a0565))
* wait for pr checks in the merge queue's ticks, not in jobs (#106) ([01ddbb1](https://github.com/brad-jones/doup-openspec/commit/01ddbb1421613ae50d2dd113c46e07a6bf79a27e)), closes [#106](https://github.com/brad-jones/doup-openspec/issues/106)
* **doup:** update ai from 7.1.17 to 7.1.18 ([d450d5f](https://github.com/brad-jones/doup-openspec/commit/d450d5f85cffbdaa2cfbdf3d406fb188ab1c7853))
* bump doup to v0.1.7 ([7599a90](https://github.com/brad-jones/doup-openspec/commit/7599a907c13697aea538844c49860fcb5ad8a8cc))
* document the actions policy the merge queue events need ([5a9705f](https://github.com/brad-jones/doup-openspec/commit/5a9705fe1c6acec689ae39f9663fc965abf6f7ec))

### [v0.1.7](https://github.com/brad-jones/doup-openspec/compare/v0.1.6...v0.1.7) (2026-12-23)

#### Added

* **scripts:** comment why codex-resolve left a thread open ([606a32b](https://github.com/brad-jones/doup-openspec/commit/606a32bff4391b907ab1f1474db8beebf933e2f7))

#### Fixed

* **core:** neutralise mentions & references in release notes as HTML (#96) ([d23bf68](https://github.com/brad-jones/doup-openspec/commit/d23bf68d75d3c0b300bec835b467ec63dd58d301)), closes [#96](https://github.com/brad-jones/doup-openspec/issues/96)
* lock the doup plugin as an exact tag ([2d113df](https://github.com/brad-jones/doup-openspec/commit/2d113dfdb3f905856ed26719ba0844986decbeaf))

#### Changed

* merge pull requests through an actions-native merge queue (#99) ([3b95f9b](https://github.com/brad-jones/doup-openspec/commit/3b95f9b003c7db8ddc4e0e9a594014c549281bdd)), closes [#99](https://github.com/brad-jones/doup-openspec/issues/99)
* check pull requests rebased onto master through a reusable workflow (#98) ([5a9cb6a](https://github.com/brad-jones/doup-openspec/commit/5a9cb6a2dbdf274fa2312fe1ebc4c5aae36e5ae5)), closes [#98](https://github.com/brad-jones/doup-openspec/issues/98)
* skip ai reviews for pull requests that conflict with their base (#97) ([ef5fdb0](https://github.com/brad-jones/doup-openspec/commit/ef5fdb08bc79bdf3ac8d3784053185441d4bdeb1)), closes [#97](https://github.com/brad-jones/doup-openspec/issues/97)
* **openspec:** archive skip-tests-for-docs-only-prs ([15c5610](https://github.com/brad-jones/doup-openspec/commit/15c56108f4753b49408ea7c7de1e3b98506cd931))
* skip tests for docs-only pull requests ([e5046fb](https://github.com/brad-jones/doup-openspec/commit/e5046fb19091c00b6155c7e71a78190a79df2652))
* **openspec:** carry the docs-only rule into checks.yaml & the queue ([3fa878f](https://github.com/brad-jones/doup-openspec/commit/3fa878f32cf94d2ca733002ba39fbcb6f71fc143))
* **openspec:** propose skip-tests-for-docs-only-prs ([209ae2d](https://github.com/brad-jones/doup-openspec/commit/209ae2d89236af84b60d499ab327ec4e7b788373))
* **openspec:** watch for conflicts for the whole PR run ([062aa5a](https://github.com/brad-jones/doup-openspec/commit/062aa5af5598cae92ab121c958773782fc338e24)), closes [#86](https://github.com/brad-jones/doup-openspec/issues/86)
* **openspec:** propose add-merge-queue ([7e17b83](https://github.com/brad-jones/doup-openspec/commit/7e17b837dee0ad44a2b5b69a1753f720a9891436)), closes [#88](https://github.com/brad-jones/doup-openspec/issues/88)
* **openspec:** propose add-rebased-checks-workflow ([1bd08b4](https://github.com/brad-jones/doup-openspec/commit/1bd08b481cebed0059aa3c7cdbd389a7cfcc0ed3)), closes [#88](https://github.com/brad-jones/doup-openspec/issues/88)
* **openspec:** propose skip-ai-review-on-merge-conflicts ([c347c3a](https://github.com/brad-jones/doup-openspec/commit/c347c3a9e95c2a3fc1d95b2b88cd173109b82c45)), closes [#86](https://github.com/brad-jones/doup-openspec/issues/86)
* **adr:** propose ADRs for rebased PR checks & a merge queue ([1d0ea86](https://github.com/brad-jones/doup-openspec/commit/1d0ea8652fc1d1a3c6710e5edb8afb1b32d7705f)), closes [#86](https://github.com/brad-jones/doup-openspec/issues/86) [#88](https://github.com/brad-jones/doup-openspec/issues/88)
* skip pull request checks & the gate on draft PRs ([4d82fa0](https://github.com/brad-jones/doup-openspec/commit/4d82fa04590257d3d1f3ab332c4a85ccb833e07e))
* **doup:** update github.com/charmbracelet/x/ansi from v0.12.1 to v0.12.2 ([5e91f73](https://github.com/brad-jones/doup-openspec/commit/5e91f73f8dba26141a6267ad7730ac0f41875ed5))
* **doup:** update ai from 7.1.16 to 7.1.17 ([dbe9361](https://github.com/brad-jones/doup-openspec/commit/dbe9361fcb2d16f3fad4ed8249628139c758a6a7))
* lock the doup plugin ([374463a](https://github.com/brad-jones/doup-openspec/commit/374463a0ee9a74c7e083d3223f80ce348cb7ff42))
* drop display_report from the Claude review step ([38bf653](https://github.com/brad-jones/doup-openspec/commit/38bf6530a388742dccb4a8593bc64e6bda138225))
* allow the brad-jones bot to trigger the Claude review ([85d8026](https://github.com/brad-jones/doup-openspec/commit/85d80260644e0957f54960d4433b95378f782288))
* bump the doup action in the update workflow to v0.1.6 ([9b8c91f](https://github.com/brad-jones/doup-openspec/commit/9b8c91f7af63e546075572600b01ee970033c38d))
* enable the javascript ecosystem in doup.yaml ([9c0a6e3](https://github.com/brad-jones/doup-openspec/commit/9c0a6e3952b2e5c47b76a592af4a7825359ed80f))

### [v0.1.6](https://github.com/brad-jones/doup-openspec/compare/v0.1.5...v0.1.6) (2026-12-22)

#### Added

* **ecosystem-javascript:** add the javascript ecosystem plugin (#64) ([76d0273](https://github.com/brad-jones/doup-openspec/commit/76d0273eb6bab395648c1ef9ff584c3de7ccde7a)), closes [#64](https://github.com/brad-jones/doup-openspec/issues/64)
* **ecosystem-cargo:** add the cargo ecosystem plugin (#65) ([72b1aa1](https://github.com/brad-jones/doup-openspec/commit/72b1aa1dfb7856dfa8d84acba824ca5f4e96f24b)), closes [#65](https://github.com/brad-jones/doup-openspec/issues/65) [#39](https://github.com/brad-jones/doup-openspec/issues/39)
* add the doup ecosystem plugin (#66) ([cf98486](https://github.com/brad-jones/doup-openspec/commit/cf984866951516b318332a3def34d46806796569)), closes [#66](https://github.com/brad-jones/doup-openspec/issues/66)
* add the github notes plugin (#62) ([eaf7216](https://github.com/brad-jones/doup-openspec/commit/eaf72165eb218a54c74b801eb10df7523cd06d17)), closes [#62](https://github.com/brad-jones/doup-openspec/issues/62)
* add notes plugins that fill in missing release notes (#60) ([8f0ae49](https://github.com/brad-jones/doup-openspec/commit/8f0ae495a9e7774c5f5c6048eb60dda97da21367)), closes [#60](https://github.com/brad-jones/doup-openspec/issues/60)
* **skills:** add openspec-factory autopilot skill (#59) ([413f5d8](https://github.com/brad-jones/doup-openspec/commit/413f5d88dcae21127682def79f73b4734af0e14a)), closes [#59](https://github.com/brad-jones/doup-openspec/issues/59)
* **apm:** add watch-pr skill (#57) ([b66f025](https://github.com/brad-jones/doup-openspec/commit/b66f025a10f013f368360c67eccac4b96c080160)), closes [#57](https://github.com/brad-jones/doup-openspec/issues/57)

#### Changed

* move plugins under projects/doup_plugins & namespace the Taskfiles ([1e0abaf](https://github.com/brad-jones/doup-openspec/commit/1e0abaf0251ec3c3b1ace4c06b4641b06ab7e9e8))
* attest release images from the release script (#67) ([a546ba4](https://github.com/brad-jones/doup-openspec/commit/a546ba4b66aaff858cd4c6bc1232edbcd3b3570d)), closes [#67](https://github.com/brad-jones/doup-openspec/issues/67)
* **skills:** leave waiting for reviews to the approve job in watch-pr ([6061003](https://github.com/brad-jones/doup-openspec/commit/60610037949ca80a9a26b91f52dde1a00522f601))
* approve the pr once every reviewer is happy ([ce074e0](https://github.com/brad-jones/doup-openspec/commit/ce074e0dceb421933d0d3d394feede942bd09b3f))
* open the release pr as a github app & skip pr checks for it ([897bd03](https://github.com/brad-jones/doup-openspec/commit/897bd032527d086a659d230bd9139ad691ef2e47))
* run the claude review at high effort ([5b0c50f](https://github.com/brad-jones/doup-openspec/commit/5b0c50f48702b35fc6a851a08890c264e5842ace))
* grant contents write so the review job can resolve threads ([ce41dc8](https://github.com/brad-jones/doup-openspec/commit/ce41dc8c3fccfcaaac5e4fd1d96c80af9a0788aa))
* **skills:** let watch-pr detect early whether a Copilot review is coming ([8d79f0f](https://github.com/brad-jones/doup-openspec/commit/8d79f0fe382cdd8dfdb8e55ee26249f598e9d150))
* resolve fixed Codex review threads before requesting a new review ([a0cc92b](https://github.com/brad-jones/doup-openspec/commit/a0cc92b61341deb64b2df56bcce0b3bb0d8cda8e))
* let the caveman review job resolve its own fixed review threads ([603d37d](https://github.com/brad-jones/doup-openspec/commit/603d37de2bacc16831b91d1d0f2c2a714a35f2d7))
* **ecosystem_go:** read module release notes through the github notes plugin (#63) ([a394a20](https://github.com/brad-jones/doup-openspec/commit/a394a20c4aedf09830e6b72a25e857e0f7e27909)), closes [#63](https://github.com/brad-jones/doup-openspec/issues/63)
* **skills:** make watch-pr wait for Copilot, Claude and Codex reviews ([1160944](https://github.com/brad-jones/doup-openspec/commit/11609440f8a202e2c41b6d8a6658fb19d04f6973))
* use a PAT connected to my human account so that copilot and codex reviews actually get triggered ([52b9d67](https://github.com/brad-jones/doup-openspec/commit/52b9d6762a9e80f56b35b884029a3d6d14f2deb5))
* **apm:** remove note about git signing ([9e4f6b3](https://github.com/brad-jones/doup-openspec/commit/9e4f6b37325e8736cfad6b2dc76672210a427a37))
* request Copilot and Codex reviews in the caveman review job ([30b56d0](https://github.com/brad-jones/doup-openspec/commit/30b56d06db3852a8d05f0fb13fd00b81556fedd8))
* make the caveman review track open issues across runs ([645caef](https://github.com/brad-jones/doup-openspec/commit/645caefd4784759f2835eb1710887900629a8088))
* run the caveman review after checks and tests pass ([3f4f50d](https://github.com/brad-jones/doup-openspec/commit/3f4f50dd58cd98db81229edeb00099d00415b828))
* add caveman pull request review workflow ([0b91e08](https://github.com/brad-jones/doup-openspec/commit/0b91e085eee7f296da6900925f86105196307973))
* **apm:** add the caveman-review skill ([e5b260d](https://github.com/brad-jones/doup-openspec/commit/e5b260de0966473adde8a4aadbba3eaeed1bacb8))
* move to new github app ([b59e83a](https://github.com/brad-jones/doup-openspec/commit/b59e83a5699f8f415708886d68d68780ffe3cb0a)), closes [#61](https://github.com/brad-jones/doup-openspec/issues/61)
* run build in parallel with checks ([d3682ac](https://github.com/brad-jones/doup-openspec/commit/d3682ac2691f19a9ff3b2e9edeb5a196ac574383))
* **apm:** add the typescript lsp to help agents with ts code ([81cf29d](https://github.com/brad-jones/doup-openspec/commit/81cf29d9047c2bcee8021fa1fbfc8a32f755cb23))
* **go:** now that we actually have a go workspace, we can remove this ([a7c10e0](https://github.com/brad-jones/doup-openspec/commit/a7c10e0655252e9fb9bd6f11ce47a8d348db535c))
* **apm:** remove apm init now that we are committing all the generated files ([74e9345](https://github.com/brad-jones/doup-openspec/commit/74e9345d5ce8e740abb692fa7a6f272a871c7d2e))
* **apm:** accept upstream formatting now that we have ignored these files with dprint ([b1dccd7](https://github.com/brad-jones/doup-openspec/commit/b1dccd782352b315cba10715be18ba4e888dad6a))
* **dprint:** exclude apm generated outputs from formatting ([2f98953](https://github.com/brad-jones/doup-openspec/commit/2f989532430d066beadb4c1c908dc3ee48d58241))
* migrate jactionlint to arbitre v3.1.0 ([81055d6](https://github.com/brad-jones/doup-openspec/commit/81055d67dc0199fed3445792a0ed5999e6b653f8))
* **doup:** bump to v0.1.5 ([9c291ea](https://github.com/brad-jones/doup-openspec/commit/9c291eac5b44c7c4c5eac80d4b5ed2d9dbe6d76d))

### [v0.1.5](https://github.com/brad-jones/doup-openspec/compare/v0.1.4...v0.1.5) (2026-12-19)

#### Added

* **release:** push the proxy image as next before building doup & pin its digest (#53) ([6008efc](https://github.com/brad-jones/doup-openspec/commit/6008efc38977cd92301f5b4e88d2995c4ce0db07)), closes [#53](https://github.com/brad-jones/doup-openspec/issues/53) [#41](https://github.com/brad-jones/doup-openspec/issues/41)
* **release:** tag the proxy image latest ([9c20796](https://github.com/brad-jones/doup-openspec/commit/9c207968e8d7f631a1934b48b4f574616ac9c12b))
* **release:** add curl | sh & PowerShell install scripts ([1b1e4c7](https://github.com/brad-jones/doup-openspec/commit/1b1e4c7934fa44ac173ae0fcea5f319482813120)), closes [#23](https://github.com/brad-jones/doup-openspec/issues/23)

#### Fixed

* install bun dependencies before openrpc generation (#54) ([9539f68](https://github.com/brad-jones/doup-openspec/commit/9539f68cb3990208165467da1f48d8cc7070f1fe)), closes [#54](https://github.com/brad-jones/doup-openspec/issues/54)
* **git:** retry transient network failures, bound the GitHub clone test (#46) ([73f10ae](https://github.com/brad-jones/doup-openspec/commit/73f10ae331283cd2a572af6dacb2668825a587d6)), closes [#46](https://github.com/brad-jones/doup-openspec/issues/46)
* **release:** clean up the installers' staged files ([b1c060d](https://github.com/brad-jones/doup-openspec/commit/b1c060d1feb1b59b8efaeda06516207607f691c2))
* **release:** harden install.ps1 & scope the install.sh tests to Unix ([10ccab9](https://github.com/brad-jones/doup-openspec/commit/10ccab97e670744fde9a40b46213029b62a5c76c))

#### Changed

* **doup:** update github.com/moby/moby/api from v1.55.0 to v1.57.1 ([fde1927](https://github.com/brad-jones/doup-openspec/commit/fde192726dd033af2deb2636b6039dc243268592))
* **doup:** update github.com/aws/aws-sdk-go-v2 from v1.49.1 to v1.51.1 ([b25a11d](https://github.com/brad-jones/doup-openspec/commit/b25a11dc1022480dba5ff9ea24afaf99f680589a))
* **doup:** update golang.org/x/sync from v0.22.0 to v0.25.0 ([018db0d](https://github.com/brad-jones/doup-openspec/commit/018db0dbbc92ca14e7a7c32f6ad3bb585ffdb198))
* **doup:** update golang.org/x/crypto from v0.61.0 to v0.62.0 ([343287f](https://github.com/brad-jones/doup-openspec/commit/343287fddc63cf654b938a69cadd5a9245546d46))
* **doup:** update google.golang.org/grpc from v1.85.0 to v1.86.0 ([ca4cc4d](https://github.com/brad-jones/doup-openspec/commit/ca4cc4d4cce92badd1a88b8f8d83f51fb4bf11e7))
* **doup:** update charm.land/bubbles/v2 from v2.0.0 to v2.2.2 ([05d2325](https://github.com/brad-jones/doup-openspec/commit/05d2325728bdb32c3ec4839b8f8e67d6c28fa4b3))
* **proxy:** loosen the identity timing bound that flakes on CI ([e495bd8](https://github.com/brad-jones/doup-openspec/commit/e495bd877b524295fba606ac805aa40b089c8481))
* bump setup-pixi, create-github-app-token and doup actions ([9e9a161](https://github.com/brad-jones/doup-openspec/commit/9e9a16167ab00102e1052097f5894d209847055c))
* committing the apm generated files ([500596a](https://github.com/brad-jones/doup-openspec/commit/500596a584e13abf3cbd047335b0afbfe91e2b08))
* go back to normal github runners ([e9e841b](https://github.com/brad-jones/doup-openspec/commit/e9e841b2519a554442894da8cda356ee07f72c61))
* run end to end packages one at a time ([1a20c74](https://github.com/brad-jones/doup-openspec/commit/1a20c74a9200387e8d4d61b0677b53a088533daf))
* add avrea runners to jactionlint ([e723202](https://github.com/brad-jones/doup-openspec/commit/e723202b44f5d227b48173febdad4d90dc227007))
* try out avrea with this code base ([8cbaf53](https://github.com/brad-jones/doup-openspec/commit/8cbaf53ef112d5195dc3c46321f8943491ef5df5))
* split end to end tests from cached integration tests ([02ed293](https://github.com/brad-jones/doup-openspec/commit/02ed293d38db8f35c6a5bbbb0486ca9e7fefb9fc))
* **scripts:** run go tests & lint across modules in one go ([bb0fd06](https://github.com/brad-jones/doup-openspec/commit/bb0fd06f46074657655c87c9566885cf06e5bd31))
* keep the pipe's server end open through the reaper handshake ([d82fd9c](https://github.com/brad-jones/doup-openspec/commit/d82fd9c6b01fcfff13b98fa2b1234b7b1c143eae))
* **doup:** update golang.org/x/text from v0.14.0 to v0.45.0 ([fe7a7df](https://github.com/brad-jones/doup-openspec/commit/fe7a7dfdd86e9a6911d5ddec5c82fc28e43eed74))
* **doup:** update github.com/Microsoft/go-winio from v0.6.2 to v0.6.4 ([3d77aac](https://github.com/brad-jones/doup-openspec/commit/3d77aac334f734d1429822ca6965d4db962bd634))
* **doup:** update github.com/klauspost/compress from v1.19.2 to v1.21.0 ([9ce489c](https://github.com/brad-jones/doup-openspec/commit/9ce489cb76f14d6469c6933c740e19690abf15ba))
* **doup:** update golang.org/x/sys from v0.50.0 to v0.51.0 ([e18cbba](https://github.com/brad-jones/doup-openspec/commit/e18cbba6e53673349872ca3c5ba3d4460f56f394))
* **doup:** update golang.org/x/crypto/x509roots/fallback from v0.0.0-20261211175646-6ecee1051c3c to v0.0.0-20261216131220-24b868333c62 ([fbe8655](https://github.com/brad-jones/doup-openspec/commit/fbe8655e31f92866dbed6e5c975ee754434b06a2))
* **doup:** update go.opentelemetry.io/proto/otlp from v1.11.0 to v1.12.0 ([ca27cb7](https://github.com/brad-jones/doup-openspec/commit/ca27cb7bd3f04d15cfcd7d16bff854039d58ca9e))
* **doup:** update golang.org/x/net from v0.64.0 to v0.65.0 ([d46d074](https://github.com/brad-jones/doup-openspec/commit/d46d0748b9e00e4efcd8088dbffad91fdffccc41))
* **doup:** update github.com/charmbracelet/x/ansi from v0.12.0 to v0.12.1 ([c9fdd67](https://github.com/brad-jones/doup-openspec/commit/c9fdd670e15ee5070a99b9e324873c714af1f8f0))
* **doup:** bump lock file ([2753424](https://github.com/brad-jones/doup-openspec/commit/2753424976bdbee101e6bc3ce0a1876fa3dcbd55))

### [v0.1.4](https://github.com/brad-jones/doup-openspec/compare/v0.1.3...v0.1.4) (2026-12-18)

#### Added

* **core:** link a dependency's next & latest pull requests to each other ([e2a878f](https://github.com/brad-jones/doup-openspec/commit/e2a878f9c0cbe5d5bd05f101a71537d8aa06b25b)), closes [#25](https://github.com/brad-jones/doup-openspec/issues/25)
* **ecosystem-go:** report go.sum as the lock file ([4b4655e](https://github.com/brad-jones/doup-openspec/commit/4b4655efa7077a4aa1e64cab44ba3a27c02b7ff1)), closes [#21](https://github.com/brad-jones/doup-openspec/issues/21)
* **cli:** show each action being carried out, with its tool's output ([5af6c05](https://github.com/brad-jones/doup-openspec/commit/5af6c05bdcb4ed78c92b1b4d76ea5e2c82d844cf))
* **core:** report actions' steps, tools & output as events ([8080d96](https://github.com/brad-jones/doup-openspec/commit/8080d96a3cd24df3f3dc000a85447fe2e87f207b))
* **host:** report & log tool output as it is written ([0ee5df6](https://github.com/brad-jones/doup-openspec/commit/0ee5df61d5c9165f252678b6424d8a99d8e2b5dc))
* **cli:** draw progress live in a terminal & as records elsewhere ([b273a0d](https://github.com/brad-jones/doup-openspec/commit/b273a0da88f4f5adb6e89795c611235c14b72232)), closes [#19](https://github.com/brad-jones/doup-openspec/issues/19)
* **core:** log the moments progress shows at debug ([bbd1a32](https://github.com/brad-jones/doup-openspec/commit/bbd1a32767859badff6225146799f3d8dd88769f))
* **cli:** show task lines & add preview-progress dev command ([56761fc](https://github.com/brad-jones/doup-openspec/commit/56761fcbdac90cb30ba2f24b48212476ce0ca69e))
* **core:** report slow work as task events ([fd9f38d](https://github.com/brad-jones/doup-openspec/commit/fd9f38df8a6c58a9457311ef639f11956d591f87))
* **sandbox:** report image pull progress to a listener ([7a0f3c7](https://github.com/brad-jones/doup-openspec/commit/7a0f3c77b12e6f45197cfebddde606a2e3fc2c4a))
* **cli:** add doup init, a guided onboarding for the repo checked out ([5b9c6f5](https://github.com/brad-jones/doup-openspec/commit/5b9c6f5dfb5862c71cd9d135242f4d24c8d655d2))
* **core:** add DiscoverInit & Init, which set a repo up for doup ([8598b02](https://github.com/brad-jones/doup-openspec/commit/8598b02357300af98fb2294bff45018302846e73))
* **git:** add ListFiles, which lists a checkout's files as git sees them ([0330e0e](https://github.com/brad-jones/doup-openspec/commit/0330e0e97fe37080ba9e44c0179940deba51a0b8))

#### Fixed

* **core:** escape a linked pull request's URL & return its final metadata ([ea86d36](https://github.com/brad-jones/doup-openspec/commit/ea86d36e7f3f697ff52b04044c4da6b3131d4f40))
* **ecosystem-go:** don't follow or swallow errors reading go.sum ([7ec8536](https://github.com/brad-jones/doup-openspec/commit/7ec8536970aa836131f80fb85121d5de210e6ccf))
* **ecosystem-go:** cap every note source and flag cut-off changelogs ([249e4d4](https://github.com/brad-jones/doup-openspec/commit/249e4d4e01b84e307604acbf00bc1251567ebe9d))
* **ecosystem-go:** read changelogs over 1 MB and cap note bodies ([da48865](https://github.com/brad-jones/doup-openspec/commit/da48865c3f5257d7cf3660d5439a0a17579777aa)), closes [#10](https://github.com/brad-jones/doup-openspec/issues/10)
* **git:** keep Windows paths unescaped in the not-a-repo error ([e8fb6e5](https://github.com/brad-jones/doup-openspec/commit/e8fb6e5e718a69aca24f6a7254e361e7f130442c))
* **core:** report updates as each lookup completes ([246943f](https://github.com/brad-jones/doup-openspec/commit/246943f1518029a5d6fefde3ec85f22bf47a0e05))
* **plugins:** stop forcing cache revalidation on reads ([c603081](https://github.com/brad-jones/doup-openspec/commit/c603081abf3bca89cd978f250e05143c723d5790))

#### Changed

* send GITHUB_TOKEN to the PR integration tests ([a605921](https://github.com/brad-jones/doup-openspec/commit/a605921203051892a9cfe8fc68bfb8703691da51))
* **core:** cover linking paired pull requests end to end ([e3bf978](https://github.com/brad-jones/doup-openspec/commit/e3bf97829ed678fddff9e6d70b33161ba56f7bee))
* **openspec:** archive add-execute-progress and sync its specs ([fe35f23](https://github.com/brad-jones/doup-openspec/commit/fe35f23ca14ffb287cb2172be800a5db1ee25321))
* **openspec:** archive add-live-progress and sync its specs ([00dd5c7](https://github.com/brad-jones/doup-openspec/commit/00dd5c70686b4f2047368f5fa473ee1aead83254))
* **openspec:** archive add-task-progress and sync its specs ([13d08d1](https://github.com/brad-jones/doup-openspec/commit/13d08d16105090709c7db017228e9f5994d1435c))
* **doup:** bump doup lockfile ([e6c23da](https://github.com/brad-jones/doup-openspec/commit/e6c23daf94bca760e7f99e0b763dfb9782c1bf79))
* **openspec:** archive add-doup-init-command and sync its specs ([47e3c67](https://github.com/brad-jones/doup-openspec/commit/47e3c67ef0a9b67e4106dfd1481c7f75dbdfe63a))
* **decisions:** add ADR-0040, ask interactive questions with huh ([d518a49](https://github.com/brad-jones/doup-openspec/commit/d518a49a3f86d765b6d08f130eb435f91d91546d))
* add the scripts/doup dev launcher & build:doup_plugins task ([80a4ac8](https://github.com/brad-jones/doup-openspec/commit/80a4ac82dcb17927286a89e5ff88d63a52695639))

### [v0.1.3](https://github.com/brad-jones/doup-openspec/compare/v0.1.2...v0.1.3) (2026-12-17)

#### Added

* **cli:** add doup self-update ([2bb3f00](https://github.com/brad-jones/doup-openspec/commit/2bb3f00bf4433c72862d6b438c4bb64e7b3b173a))
* **selfupdate:** add doup_selfupdate, which finds, verifies & installs releases ([9e170f9](https://github.com/brad-jones/doup-openspec/commit/9e170f926fd8ae7b1b9daa933250b9e72d544d87))
* **core:** add PlanUpgrade, which upgrades a repo config's plugins ([b8199d6](https://github.com/brad-jones/doup-openspec/commit/b8199d641182a332861a4b97d9aef1f63b0d65d2))
* **cli:** add doup cache ([a32458b](https://github.com/brad-jones/doup-openspec/commit/a32458bc17933c5ad47b4e7d080b50d5433da717))
* **core:** add doup's cache dir, ReadCaches & ClearCaches ([832a86c](https://github.com/brad-jones/doup-openspec/commit/832a86c4630604066a8c4fc08e557c7570991ecc))
* **proxy:** read & clear a cache dir without a running proxy ([3c68247](https://github.com/brad-jones/doup-openspec/commit/3c682478c1c411779c3a89034fa488a333938c0d))
* **cli:** add doup remove ([79cf5cc](https://github.com/brad-jones/doup-openspec/commit/79cf5cc33f605b4262be7473a2f93d8e6d9bdaae))
* **core:** add Remove, which removes ecosystem plugins from the repo config ([921f843](https://github.com/brad-jones/doup-openspec/commit/921f8430034535b496b66a1651eec36a61ada11c))
* **cli:** add doup add ([a562e1d](https://github.com/brad-jones/doup-openspec/commit/a562e1dd2c220dcf2c9f90a36e304a90799badbe))
* **core:** add Add, which adds ecosystem plugins to the repo config ([6986c5b](https://github.com/brad-jones/doup-openspec/commit/6986c5bc8bb4011a9b4fb7a3b002b99ee427b9b5))
* **config:** record whether a plugin reference gave a version ([25e597e](https://github.com/brad-jones/doup-openspec/commit/25e597e1eaca57add69828545571f24e1c823a83))

#### Fixed

* **config:** keep each item's comments when saving removed sequence items ([45df242](https://github.com/brad-jones/doup-openspec/commit/45df242946135d9130b9ac22a552e259dcfb1f0e))

#### Changed

* **cli:** resolve symlinks in the temp repo path ([417d03f](https://github.com/brad-jones/doup-openspec/commit/417d03fb8286e5359e3c567dc3e773108f30fe5b))
* **openspec:** archive add-doup-self-update-command and sync its specs ([cebb8c7](https://github.com/brad-jones/doup-openspec/commit/cebb8c745b416312a9671f3d03a2ca79e4a7d008))
* give the integration tests a GitHub token ([56b235f](https://github.com/brad-jones/doup-openspec/commit/56b235f6b7344dabdb634582e6ef6108d6de1e23))
* **adr:** record ADRs 0038 & 0039 for verifying & installing self-updates ([563ca8b](https://github.com/brad-jones/doup-openspec/commit/563ca8be367530879db21a42105a40a1c2ff7b69))
* **openspec:** archive add-doup-cache-command and sync its specs ([4c5fcb1](https://github.com/brad-jones/doup-openspec/commit/4c5fcb136aeb0b0e3674969ca27aa2ac5c5f5cd5))
* **adr:** record ADR 0037 for keeping doup's caches under one cache dir ([b832a95](https://github.com/brad-jones/doup-openspec/commit/b832a95b97e212b8842b511190aec2895416ca28))
* **openspec:** archive add-doup-remove-command and sync its specs ([8b680cf](https://github.com/brad-jones/doup-openspec/commit/8b680cf2493604d882a57442194b781f290fe32a))
* **openspec:** archive add-doup-add-command and sync its specs ([a4629bb](https://github.com/brad-jones/doup-openspec/commit/a4629bb0a38cbd382be421156509a4c447c778b9))
* **cli:** split the lock report into its entries & last line ([33035b4](https://github.com/brad-jones/doup-openspec/commit/33035b4345d6a0f58d4641bbb031cfbaa802ca94))
* **core:** split Lock into planning a lock & writing it ([302b6d1](https://github.com/brad-jones/doup-openspec/commit/302b6d1efcbd8484bdd557bb82062801e7e271a3))
* write the pixi version inline in setup-pixi steps ([359f19f](https://github.com/brad-jones/doup-openspec/commit/359f19f117f45425155117d58a17aae80291cb17))
* **adr:** name pr-checks.yaml in ADR-0032's confirmation ([3e5255f](https://github.com/brad-jones/doup-openspec/commit/3e5255fa710f90d4f6b4182eb265e6c7fad36708))
* lint and test pull requests, gated by one required check ([ace8bfe](https://github.com/brad-jones/doup-openspec/commit/ace8bfea1c28b6ee0a8d44c19eebf7ee73038b06))
* **action:** document the permissions the action's token needs ([ab6f662](https://github.com/brad-jones/doup-openspec/commit/ab6f662e0ba8e975da2f9407c70e474a35c6c601))
* verify doup's provenance with the GitHub App's token ([0792d21](https://github.com/brad-jones/doup-openspec/commit/0792d2170c6cc50c0e9373754347ec53d2d535f0))
* run doup daily with its own GitHub Action ([896e4ff](https://github.com/brad-jones/doup-openspec/commit/896e4ffaa3240db7cec0cfde4a8d935cfd01f112))
* **openspec:** archive add-github-action and sync its specs ([0e1d9d7](https://github.com/brad-jones/doup-openspec/commit/0e1d9d7fdec1391fc4c09a514afe35af9c1034eb))

### [v0.1.2](https://github.com/brad-jones/doup-openspec/compare/v0.1.1...v0.1.2) (2026-12-16)

#### Added

* **action:** add the doup GitHub Action ([10865c6](https://github.com/brad-jones/doup-openspec/commit/10865c6c6a638361cadbbd7779f47e66a3f440e5))
* **cli:** add doup lock ([e0587da](https://github.com/brad-jones/doup-openspec/commit/e0587da80439ca3c7dc822ffaa8e23ceec69dca3))

#### Changed

* commit the GitHub Action in release PRs and check it on release ([e3eb1b1](https://github.com/brad-jones/doup-openspec/commit/e3eb1b1e4a18c9f1e47544d2b69e897a4470436d))
* **openspec:** add the add-github-action change ([ae6f8d3](https://github.com/brad-jones/doup-openspec/commit/ae6f8d3650c0c045b424dd0a2bcf464eb2f29c91))
* **adr:** record ADRs 0034 and 0035 for the GitHub Action ([4f6fa3a](https://github.com/brad-jones/doup-openspec/commit/4f6fa3ab9d56c31b34d50db10d221d5c24385e29))
* **openspec:** archive add-doup-lock-command and sync its specs ([2206be1](https://github.com/brad-jones/doup-openspec/commit/2206be13646ce8803f153b23a5a699605d88fee3))
* **cli:** check doup lock says the registry refused a missing image ([b662ebe](https://github.com/brad-jones/doup-openspec/commit/b662ebea2d7a592a6b740fce6e71343950ca3729))
* **openspec:** complete the add-doup-lock-command tasks ([3df717a](https://github.com/brad-jones/doup-openspec/commit/3df717a5c979a86504615077350dd13e09b13002))
* lock this repo's plugins to their 0.1 releases ([1c02f1a](https://github.com/brad-jones/doup-openspec/commit/1c02f1a87f2967c087f46cb8ddd8e02a51aea1f6))
* **openspec:** plan add-doup-lock-command ([90c1983](https://github.com/brad-jones/doup-openspec/commit/90c19833ecfa0a993660b57cf8e0dcde276b7284))
* **openspec:** archive add-release-pipeline and sync its specs ([280ee28](https://github.com/brad-jones/doup-openspec/commit/280ee28e0524504230f2ad6ede36a45375fd3125))
* **openspec:** complete the add-release-pipeline tasks ([2df6e97](https://github.com/brad-jones/doup-openspec/commit/2df6e974c68e9916fe774d7eacba6bde0dd675df))
* **adr:** accept ADRs 0032 and 0033 ([a06e9c3](https://github.com/brad-jones/doup-openspec/commit/a06e9c318ef5e7cc6075d41830df9f46522e2dbd))

### [v0.1.1](https://github.com/brad-jones/doup-openspec/compare/v0.1.0...v0.1.1) (2026-12-16)

#### Fixed

* make the images' binaries executable whatever the build context ([74ad325](https://github.com/brad-jones/doup-openspec/commit/74ad3259af47c8bf1b5597802ac7385548b0a9f0))

#### Changed

* **openspec:** attest archives in the build job in add-release-pipeline ([43a700f](https://github.com/brad-jones/doup-openspec/commit/43a700f5e6d20b6ed70c484a6123ec8da3cbb05e))
* attest the archives in the job that builds them ([a813b31](https://github.com/brad-jones/doup-openspec/commit/a813b319a6d8c2bef6d503701de8663b77eb7f43))
* **openspec:** mark the v0.1.0 release checks done ([e7f26fc](https://github.com/brad-jones/doup-openspec/commit/e7f26fcb63874a8a5a9bb71f37ec41b76a864d86))
* drop a patch version's heading from its release notes ([b03766c](https://github.com/brad-jones/doup-openspec/commit/b03766cae606e8fc7c4281b7ab02f4b9afd318b4))
* **openspec:** record the image smoke test in add-release-pipeline ([1966290](https://github.com/brad-jones/doup-openspec/commit/196629036a728b183c5951e3278c8abdad9af539))
* smoke test the images as they would be published ([b185e7b](https://github.com/brad-jones/doup-openspec/commit/b185e7b2ac8229a9659018916967063b88325364))

## v0.1.0 (2026-12-16)

### Added

* **ecosystem-go:** send the plugin's version in its User-Agent ([8b5c8b9](https://github.com/brad-jones/doup-openspec/commit/8b5c8b991254efda13f97413afc41a190c763a13))
* **cli:** add the doup_cli module ([ac4fe37](https://github.com/brad-jones/doup-openspec/commit/ac4fe374bebce3d7984ba4f7ad686b52e39db0fa))
* **core:** add the doup_core module ([6f3ccaa](https://github.com/brad-jones/doup-openspec/commit/6f3ccaaf04060a6c3a9d363f3ff825ba15ca84f4))
* **host:** resolve unlocked local images on request ([4cb3e41](https://github.com/brad-jones/doup-openspec/commit/4cb3e4189ae43e959816d153f6bcc4b1e76a8714))
* **sandbox:** report & run images by their local identity ([be6c1a1](https://github.com/brad-jones/doup-openspec/commit/be6c1a102756d2b1aef99a6ba754a8f81aba8b77))
* **registry:** add the doup_registry module ([55e45ee](https://github.com/brad-jones/doup-openspec/commit/55e45ee54b8c6142e9610b12aebbfeefa7b62db1))
* **ecosystem-go:** add the doup_ecosystem_go plugin ([b31f22a](https://github.com/brad-jones/doup-openspec/commit/b31f22ad3c5ce11ae8176301fbb7e6dfbec4c42c))
* **openspec:** add change review skill ([8900d2c](https://github.com/brad-jones/doup-openspec/commit/8900d2c8dd91cde0f00ae32150ec36e68f5e192d))
* **platform-github:** add the doup_platform_github plugin ([02ec300](https://github.com/brad-jones/doup-openspec/commit/02ec3000f9b469fe7d039a786757ef43a88c7b59))
* **host:** add the doup_host plugin host & doup_plugin interfaces ([bdec3fa](https://github.com/brad-jones/doup-openspec/commit/bdec3fa1b1ff9b6e9b6f66f5522e4f4dbb6dc879))
* **sandbox:** add the doup_sandbox container runtime ([f8709c9](https://github.com/brad-jones/doup-openspec/commit/f8709c93e12dcff0058ec129698bc7687cfbbcbb))
* **proxy:** add the doup_proxy shared HTTP(S) proxy ([fd14247](https://github.com/brad-jones/doup-openspec/commit/fd14247a866c716e9070530683bbae55a86e2792))
* **bindgen:** map tagged unions & null-only schemas to native types ([5ac1a59](https://github.com/brad-jones/doup-openspec/commit/5ac1a5919cd4bc600ecada45ad7e0909d4f17d2a))
* **netrule:** match destinations against rules ([5390778](https://github.com/brad-jones/doup-openspec/commit/539077811f45b9db6a7e45b1be7fe6773cb3c9cc))
* **bindgen:** add the doup_bindgen bindings generator ([84512c3](https://github.com/brad-jones/doup-openspec/commit/84512c394a9aefa9bbc26dce1878575719c5fe28))
* **openrpc:** add the doup_openrpc extended OpenRPC standard ([c4ac30b](https://github.com/brad-jones/doup-openspec/commit/c4ac30bd184cc4b3b9a5192d294fb8c231d03929))
* **git:** add doup_git module ([1eedc60](https://github.com/brad-jones/doup-openspec/commit/1eedc6091dc8c4009d8104d54729f282b0354080))
* **config:** require every plugin name to be unique ([6424c2d](https://github.com/brad-jones/doup-openspec/commit/6424c2dcfe7d6d5921974a243e40736cd7670fea))
* **config:** add doup_config and doup_netrule modules ([f443134](https://github.com/brad-jones/doup-openspec/commit/f443134f5bb7f7144aff1e9af1ed2cf91b394bb1))

### Fixed

* **dprint:** use golangci-lint fmt for Go files ([8a93395](https://github.com/brad-jones/doup-openspec/commit/8a93395e831e8c15ade0c32daa3e1222bf2d228c))
* **jsonrpc:** let handlers call back before NewConn returns ([81996bb](https://github.com/brad-jones/doup-openspec/commit/81996bb048fcac3314db55c04338296892e469db))

### Changed

* **openspec:** update add-release-pipeline for .convco ([b99f607](https://github.com/brad-jones/doup-openspec/commit/b99f607d72a0ebf13f25fc90f7ef3d3a4fe3bb56))
* configure convco's commit types for releases ([fbd3e55](https://github.com/brad-jones/doup-openspec/commit/fbd3e559a3ce5773dfdc2b839bed378f4036037a))
* **openspec:** mark the first green ci-cd run done ([60dd8e8](https://github.com/brad-jones/doup-openspec/commit/60dd8e80faf686d337b57d277f78f6956bd99754))
* **host:** build no fixture images when DOUP_TEST_DOCKER is false ([e6ec31f](https://github.com/brad-jones/doup-openspec/commit/e6ec31fcdb2e6e58242eb84810b8a7e8c75abaf1))
* keep temp files on the checkout's drive on Windows ([9ff9189](https://github.com/brad-jones/doup-openspec/commit/9ff918971b48e20d36f4936ec2aced3c30a6abe1))
* fix the remaining integration tests on Windows ([330e033](https://github.com/brad-jones/doup-openspec/commit/330e033f45692dfe964f0aacdda911a5150924da))
* run the integration tests on Windows and macOS ([a6d995c](https://github.com/brad-jones/doup-openspec/commit/a6d995cfda65b14c06479fc3dd65953f7392a95d))
* **openspec:** add the add-release-pipeline change ([6330387](https://github.com/brad-jones/doup-openspec/commit/633038799b12cb654d6a04113d410519a985f078))
* add the CI/CD workflow that builds, tests & releases doup ([4797d29](https://github.com/brad-jones/doup-openspec/commit/4797d29f2742396666de1c62dfc34bd55e4b3521))
* skip the Docker tests when DOUP_TEST_DOCKER is false ([02e038f](https://github.com/brad-jones/doup-openspec/commit/02e038fbd013ac798ac097b9784cbfd886d70245))
* **adr:** record ADRs 0032 and 0033 for platform tiers and releases ([de2fb54](https://github.com/brad-jones/doup-openspec/commit/de2fb549db409f6e8a86f76af8ac5abce1aadbcf))
* **openspec:** archive add-doup-cli and sync its specs ([5085068](https://github.com/brad-jones/doup-openspec/commit/50850682c6db7982dc65f2abf036bc505da421f3))
* **adr:** record ADR 0031 for exporting telemetry over OTLP HTTP or gRPC ([4728f1e](https://github.com/brad-jones/doup-openspec/commit/4728f1e449a09ad9a1c7c9a95b6314165d2bfdfb))
* **deps:** update development tool versions ([213ccdf](https://github.com/brad-jones/doup-openspec/commit/213ccdf1ac5ffc763d38048a540533ad5a3cceb0))
* **openspec:** archive add-doup-core and sync its specs ([d2bec55](https://github.com/brad-jones/doup-openspec/commit/d2bec5560ab0549e7a164d632dec58eff144f3da))
* **adr:** record ADR 0030 for reporting progress as typed events ([c3939cb](https://github.com/brad-jones/doup-openspec/commit/c3939cb351efd4a539befa29f72f183c59c51441))
* **openspec:** archive add-doup-registry and sync its specs ([4d98566](https://github.com/brad-jones/doup-openspec/commit/4d98566490cf9188d8c0d91926bf831ec65bd370))
* **adr:** record ADR 0029 for talking to OCI registries ([dc63d7f](https://github.com/brad-jones/doup-openspec/commit/dc63d7f0669a0da7bacb08453efa5401f0177a69))
* **openspec:** archive add-doup-ecosystem-go and sync its specs ([b01b243](https://github.com/brad-jones/doup-openspec/commit/b01b2435f4f49139a8813d84e38a7c90f450e421))
* **adr:** record ADRs 0027 and 0028 for the Go ecosystem plugin ([eacfff6](https://github.com/brad-jones/doup-openspec/commit/eacfff6b9384bc467bfe364c09ec4ba1f84e6540))
* **apm:** remind agents to use jaq instead of jq ([4619167](https://github.com/brad-jones/doup-openspec/commit/4619167ffa2e0240fd9c3876b17aee68a8f0620e))
* **openspec:** archive add-doup-platform-github and sync its specs ([5087255](https://github.com/brad-jones/doup-openspec/commit/508725503f94e284692ff4330e39f9fa2b4c35b8))
* **adr:** record ADR 0026 for talking to GitHub ([f0ce3d8](https://github.com/brad-jones/doup-openspec/commit/f0ce3d8aad78d41a4678d8da0944fb5eaf2fc36b))
* **openspec:** archive add-doup-host and sync its specs ([63c1fc7](https://github.com/brad-jones/doup-openspec/commit/63c1fc7e3bf74f8e1f1689ef0760c2d0886a0e48))
* **adr:** record ADRs 0024 and 0025 for the plugin host ([3f56591](https://github.com/brad-jones/doup-openspec/commit/3f5659105a389a27cca99afdf3fcb22ba3f00782))
* **openspec:** archive add-doup-sandbox and sync its specs ([b0221ca](https://github.com/brad-jones/doup-openspec/commit/b0221ca0f6c9209f668d52aab2ed0d6be2bd1a7c))
* **adr:** amend ADRs 0004 and 0006 for doup_sandbox ([7d937e2](https://github.com/brad-jones/doup-openspec/commit/7d937e2100be9142f0cffd7fa809024d8f0c1282))
* **openspec:** archive add-doup-proxy and sync its specs ([9eb469d](https://github.com/brad-jones/doup-openspec/commit/9eb469dc1af550b8524d57fa5cfdf2f3a0920782))
* **adr:** record ADR 0023 on controlling the proxy over its stdio ([8dd81bb](https://github.com/brad-jones/doup-openspec/commit/8dd81bbc0d93389c4c89005ed7fa5eee62b326d1))
* **openspec:** archive add-doup-bindgen and sync its specs ([957314e](https://github.com/brad-jones/doup-openspec/commit/957314e67e4fe5af177b2ae97fce1b206f3c81c2))
* **adr:** accept ADRs 0021 and 0022 on generated bindings ([f4a2995](https://github.com/brad-jones/doup-openspec/commit/f4a2995303248654abb63acf7e211600543ef253))
* **openspec:** archive add-doup-openrpc and sync its specs ([a40012d](https://github.com/brad-jones/doup-openspec/commit/a40012d5ec9ae0f3f92946b762d6706e8665ba5f))
* **adr:** make the protocol object optional & add an http transport ([244c30a](https://github.com/brad-jones/doup-openspec/commit/244c30a7c1a3dee77d9518656c6bf50e31bafec2))
* **openspec:** propose the add-doup-openrpc change ([2f228ee](https://github.com/brad-jones/doup-openspec/commit/2f228eebd3623b5aacdc27b4545bc57ec536eb6e))
* **adr:** make the extended OpenRPC additive & pin its version ([17261c7](https://github.com/brad-jones/doup-openspec/commit/17261c714502cf3b70ba2751f64c6fa8b41012aa))
* **adr:** accept ADRs 0019 and 0020 on driving git ([e9a86e1](https://github.com/brad-jones/doup-openspec/commit/e9a86e1baaf5c14c2cfa8c0ea52b853021dd137a))
* **openspec:** archive add-doup-git and sync its specs ([2c83d97](https://github.com/brad-jones/doup-openspec/commit/2c83d979e06d66a8b251f5662e032ab2ee96ea9c))
* **openspec:** propose the add-doup-git change ([0f07231](https://github.com/brad-jones/doup-openspec/commit/0f072315e7ddfefe3a65640ae5046b4d1752f469))
* **adr:** record git CLI and git credential decisions ([80a1786](https://github.com/brad-jones/doup-openspec/commit/80a17862a8b0a0931cb5ae1172eebb8ac82860a4))
* **adr:** accept ADR 0016 on JSON Schema config files ([1de17d2](https://github.com/brad-jones/doup-openspec/commit/1de17d234c53b20980efcf900771cf133f43366f))
* **openspec:** archive add-doup-config and sync its specs ([a7593a8](https://github.com/brad-jones/doup-openspec/commit/a7593a8e0297c0d74288f0c6182310c82d5919a7))
* **apm:** sync apm lock file ([e7b6845](https://github.com/brad-jones/doup-openspec/commit/e7b684577039b44906d5ea1d953303a1fdc8738b))
* **openspec:** propose the add-doup-config change ([6805b99](https://github.com/brad-jones/doup-openspec/commit/6805b99334c03a5f30dc407b173f91bc076e68bd))
* **adr:** record config format, plugin reference & module boundary decisions ([1be7002](https://github.com/brad-jones/doup-openspec/commit/1be700290f4f2fdbd20c49477730e8c5a75f16a4))
* **apm:** state that backwards compatibility is of no concern ([ebb4649](https://github.com/brad-jones/doup-openspec/commit/ebb4649b070f9691eba19dfaecf016587863e5be))
* **adr:** accept the bindings generator with pygls and doup_bindgen ([32bbc7e](https://github.com/brad-jones/doup-openspec/commit/32bbc7e9d8f423a6267f09592400e666f35e2a90))
* **adr:** record plugin protocol and trace context decisions ([1287bc3](https://github.com/brad-jones/doup-openspec/commit/1287bc3c6c18c06cb587ef9187dae072cc963a7e))
* **adr:** accept the shared proxy and scrub secrets in bodies ([5f95d11](https://github.com/brad-jones/doup-openspec/commit/5f95d11fc097219d5f85b623dd28edf16c568ebb))
* **adr:** record logging and tracing decisions ([d27f113](https://github.com/brad-jones/doup-openspec/commit/d27f1131ad54c3cc1f24e9f20a714d537831c4fc))
* record architecture decisions as MADR ADRs ([21acf6e](https://github.com/brad-jones/doup-openspec/commit/21acf6efdeecd8f0ac8675dca84d9c68e6190926))
* **apm:** add adr skill and link ADRs into OpenSpec ([1596e4d](https://github.com/brad-jones/doup-openspec/commit/1596e4d6fd4d0ba123e612cb7a70b769c24dd746))
* add origin story ([b711c4c](https://github.com/brad-jones/doup-openspec/commit/b711c4cb57df5d705fe119fec452ef0b8f28546c))
* initialize doup monorepo scaffolding ([a8fbd36](https://github.com/brad-jones/doup-openspec/commit/a8fbd36d6d4f6a34b2fd5ec19ba87d507cb9e725))
