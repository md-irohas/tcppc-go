# Contributing

For the development environment and coding conventions, see
[README-dev.md](README-dev.md).


## Bug reports and feature requests

Use GitHub Issues to report bugs and request features.
Choose the appropriate issue template and fill in what you can.

When reporting a bug, include steps to reproduce the problem and
relevant version information.

Remove sensitive information from logs, configuration files, and
other attachments before submitting an issue.

Do not report security vulnerabilities in issues. Follow the
[security policy](SECURITY.md) instead.


## Pull requests

- Create a branch from `develop` and target `develop` in your pull
  request.
- Write commit messages and pull request titles in English using
  [Conventional Commits](https://www.conventionalcommits.org/).
- Add or update tests for behavior changes.
- Update relevant documentation as needed.
- Make sure all CI checks pass. See [README-dev.md](README-dev.md)
  for how to run the checks locally.
- Describe your changes, explain how you tested them, and link any
  related issues.


## Merge policy

Maintainers use **Squash and merge** for pull requests into `develop`
after reviewing the changes and CI results.
