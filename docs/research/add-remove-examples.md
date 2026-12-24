# Examples of Adding and Removing Packages from other Ecosystems

This is in response to PR [#112](https://github.com/brad-jones/doup-openspec/pull/112) & issue
[#69](https://github.com/brad-jones/doup-openspec/issues/69).

After reading the example given in the PR description.

```txt
  added       javascript  javascript@^0.1.6
  added       javascript  ghcr.io/brad-jones/doup-openspec/ecosystem-javascript:0.1.6@sha256:eddfd125...
wrote /…/doup.yaml & /…/doup.lock
```

I now see that the information wasn't duplicated as such. Initially I read the 2 _"wrote"_ lines as the same value but
of course they are not, one was for `doup.yaml` and the other `doup.lock`.

To be honest I'm still not super happy with the output as #112 proposes so I have taken the liberty of capturing the
output from a series of other package managers to see if that can provide us with any inspiration.

One take away is that none of the package managers I have look at so far report what files they might be touching, at
least not at normal log levels. So I think we can just drop the _"wrote"_ lines altogether or at least make them DEBUG
logs.

If adding, does require doup to download the OCI image, then we should show a progress bar. And when it completes the
progress bar is replaced by single line like the Pixi example.

```txt
✔ Added javascript@^0.1.6 (ghcr.io/brad-jones/doup-openspec/ecosystem-javascript:0.1.6@sha256:eddfd125...)
```

Removing obviously requires no network so no progress bars needed but just like Pixi a single line will do.

```txt
✔ Removed javascript
```

If multiple packages are given to `doup add` or `doup remove` then we get multiple lines, one for each package.

```txt
$ doup add javascript go cargo
✔ Added javascript@^0.1.6 (ghcr.io/brad-jones/doup-openspec/ecosystem-javascript:0.1.6@sha256:eddfd125...)
✔ Added go@^1.2.3 (ghcr.io/brad-jones/doup-openspec/ecosystem-go:1.2.3@sha256:...)
✔ Added cargo@^1.2.3 (ghcr.io/brad-jones/doup-openspec/ecosystem-cargo:1.2.3@sha256:...)
```

As for `doup lock`, the output might look like:

```txt
$ doup lock
<suitable-emoji-here> kept github@^1.2.3 (ghcr.io/brad-jones/doup-openspec/platform-github:1.2.3@sha256:...)
<suitable-emoji-here> added go@^1.2.3 (ghcr.io/brad-jones/doup-openspec/ecosystem-go:1.2.3@sha256:...)
<suitable-emoji-here> removed javascript@^1.2.3 (ghcr.io/brad-jones/doup-openspec/ecosystem-javascript:1.2.3@sha256:...)
<suitable-emoji-here> updated cargo@^1.2.3 (ghcr.io/brad-jones/doup-openspec/ecosystem-cargo:1.2.3@sha256:...)
```

## Npm

### Adding

```txt
$ npm install chalk

added 1 package in 469ms

1 package is looking for funding
  run `npm fund` for details
```

### Removing

```txt
$ npm remove chalk

removed 1 package, and audited 1 package in 126ms

found 0 vulnerabilities
```

## Pnpm

### Adding

```txt
$ pnpm add chalk
Packages are hard linked from the content-addressable store to the virtual store.
  Content-addressable store is at: /home/BradJones/.local/share/pnpm/store/v11
  Virtual store is at:             node_modules/.pnpm
Packages: +1 (100% downloaded)
↓

dependencies:
+ chalk 6.0.1

Done in 405ms using pnpm v12.30.1
```

### Removing

```txt
$ pnpm remove chalk
Packages: -1
-

dependencies:
- chalk 6.0.1

Done in 56ms using pnpm v12.30.1
```

## Bun

### Adding

```txt
$ bun add chalk
[0.48ms] ".env"
bun add v1.4.5 (a7733435c)

installed chalk@6.0.1

1 package installed [473.00ms]
```

### Removing

```txt
$ bun remove chalk
[0.05ms] ".env"
bun remove v1.4.5 (a7733435c)

- chalk
1 package removed [6.00ms]
```

## Deno

### Adding

```txt
$ deno add npm:chalk
Created deno.json configuration file.
Add npm:chalk@6.0.1

Dependencies:
+ npm:chalk 6.0.1
```

### Removing

```txt
$ deno remove npm:chalk
Removed chalk
```

## Pixi

### Adding

```txt
$ pixi add deno
✔ Added deno >=2.9.10,<2.10
```

_NB: Pixi provides nice progress meters as it downloads a package._

Question: Does `doup` need to actually pull down the OCI image to add/lock it?

### Removing

```txt
$ pixi remove deno
✔ Removed deno
```

## Cargo

### Adding

```txt
$ cargo add rustgeek
    Updating crates.io index
      Adding rustgeek v1.0.0 to dependencies
             Features:
             + logging
             + macros
             + yaml
             - auth
             - cache
             - database
             - jobs
             - mongodb
             - multipart
             - mysql
             - openapi
             - postgres
             - realtime
             - redis
             - storage
             - testing
             - tls
    Updating crates.io index
     Locking 16 packages to highest Rust 1.100.0 compatible versions
    Updating hyper-util v0.1.21 -> v0.1.22
      Adding rustgeek v1.0.0
      Adding rustgeek-config v1.0.0
      Adding rustgeek-context v1.0.0
      Adding rustgeek-controller v1.0.0
      Adding rustgeek-core v1.0.0
      Adding rustgeek-di v1.0.0
      Adding rustgeek-error v1.0.0
      Adding rustgeek-http v1.0.0
      Adding rustgeek-macros v1.0.0
      Adding rustgeek-middleware v1.0.0
      Adding rustgeek-router v1.0.0
      Adding rustgeek-serializer v1.0.0
      Adding rustgeek-validation v1.0.0
      Adding serde_norway v0.9.42
      Adding unsafe-libyaml-norway v0.2.15
```

### Removing

```txt
$ cargo remove rustgeek
    Removing rustgeek from dependencies
```
