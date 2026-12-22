---
# Description: Pull request template for releasing a new version.

# This metadata is not applied automatically. Enter it manually.
name: Package release
about: Release a new version of the package.
title: 'Release vX.Y.Z'
labels: ['build']
assignees: 'md-irohas'
---

**Version**

vX.Y.Z


**Changes**

- #issue-number
- Other changes


**Checklist**

- [ ] Review the GitHub Actions results
    - [ ] Did lint pass? (`make lint`)
    - [ ] Did the tests pass? (`make test`)
    - [ ] Is the target branch correct and free of merge conflicts?
- [ ] Prepare the release
    - [ ] Run `make tidy` to update go.mod and go.sum if dependencies changed
    - [ ] Record the changes in CHANGELOG.md

Merge `develop` into `master` using "Create a merge commit".

After merging, create and push the tag on the target branch.

```sh
$ git switch master
$ git pull --ff-only
$ git tag vX.Y.Z
$ git push origin vX.Y.Z
```


<!--
**Notes**

- The Git tag `vX.Y.Z` is the single source of truth for the release version `X.Y.Z`. Do not hardcode it in the source code.
- Do not use release candidates.

**Release workflow**

Pushing the tag triggers the Build and Release workflow (release.yml).

1. GoReleaser derives the version from the tag and builds the Linux amd64 binary.
1. GoReleaser uploads the binary and checksums.txt to GitHub Releases.
-->
