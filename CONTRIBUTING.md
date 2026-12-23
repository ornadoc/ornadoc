# Contributing

Issues and pull requests are welcome. By taking part you agree to the [code of conduct](CODE_OF_CONDUCT.md). Report vulnerabilities privately, as the [security policy](SECURITY.md) says, not in an issue.

## Reporting a bug

[Open an issue](https://github.com/ornadoc/ornadoc/issues/new) with the version you use, the steps or a minimal document that shows the problem, and what you expected to happen.

## Making a change

For anything larger than a small fix, open an issue first so we can agree on the approach.

You need Go 1.27+. Before you send a change, run what the CI test job runs, except its PDF export:

```sh
make ci
```

`make` lists the other tasks. If you changed the output on purpose, `make golden` rewrites the end-to-end golden files: check their diff before you commit it.

## Sending a pull request

- Keep it to one change, and say what it does and why.
- Add or update a test for every fix and feature.
- Update the README when behavior changes.
- Start the commit message with a type, such as `fix: update broken links` or `feat: add an option`.
