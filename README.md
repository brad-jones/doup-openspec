# doup (built with OpenSpec)

see: <https://openspec.dev/>

Contents coming soon...

## Running doup against this repo

doup keeps this repo's own Go dependencies up to date, configured by [`doup.yaml`](doup.yaml). To run a freshly built
`doup`, its plugins & proxy against it:

```sh
task run:update -- --dry-run   # plan only: nothing is pushed & no pull request changes
task run:update                # really opens, updates & closes pull requests on brad-jones/doup-openspec
```

It needs a Docker daemon, & a GitHub token in `GITHUB_TOKEN`, else from `gh auth token -u brad-jones`. See
[projects/doup_cli](projects/doup_cli/README.md#running-it-against-this-repo).

## Releasing

Merging the release pull request publishes a release, see [docs/releasing.md](docs/releasing.md).
