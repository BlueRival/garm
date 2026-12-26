# The BlueRival fork of GARM

This repository follows [cloudbase/garm](https://github.com/cloudbase/garm). It holds fixes and features that are not in an upstream release yet.

## Branches

| Branch | Holds |
| --- | --- |
| `main` | A copy of `main` in cloudbase/garm. Nothing is committed here. |
| `main_bluerival` | The newest upstream release plus the changes listed below. This is the default branch. |

## How a change gets in

1. An issue in this repository says what is wrong or wanted.
2. A pull request into `main_bluerival` fixes it, with a test. Every check must pass.
3. The merge publishes a release. Its version is the upstream version plus a counter, for example `v0.2.2-bluerival.4`.
4. The same change, on a branch from `main`, is offered to cloudbase/garm.

## How an upstream release gets in

The workflow `Upstream release` looks every Monday for a new release of cloudbase/garm and opens an issue for it. Then:

1. Update `main`: `git fetch upstream --tags`, then push `upstream/main` to `main`.
2. Merge the tag of the release into a branch from `main_bluerival`.
3. Where the release holds one of the changes below, take the upstream version of it and remove its line from the list.
4. Open a pull request into `main_bluerival`.

## Changes that are not in an upstream release

"Offered" names the pull request in cloudbase/garm. The words are: not yet, offered, accepted, refused.

| Issue | Change | Offered |
| --- | --- | --- |
| [#1](https://github.com/BlueRival/garm/issues/1) | Live metrics arrive as soon as the dashboard connects | not yet |
| [#2](https://github.com/BlueRival/garm/issues/2) | The Runners page shows the names of scale sets | not yet |
| [#3](https://github.com/BlueRival/garm/issues/3) | The Logs page says when log streaming is off | not yet |
| [#4](https://github.com/BlueRival/garm/issues/4) | The menu highlights the open page | not yet |
| [#7](https://github.com/BlueRival/garm/issues/7) | The labels of a scale set can be changed | not yet |
| [#8](https://github.com/BlueRival/garm/issues/8) | Providers get the pool ID and extra specs of a scale set on every command | not yet |
| [#9](https://github.com/BlueRival/garm/issues/9) | A test covers the removal of runners whose instance is gone | not yet |
| [#10](https://github.com/BlueRival/garm/issues/10) | The runners of a provider can be limited across its scale sets | not yet |
| [#11](https://github.com/BlueRival/garm/issues/11) | The Setup Wizard stands out only when something is missing | not yet |
| [#13](https://github.com/BlueRival/garm/issues/13) | GARM accepts a session that GitHub already dropped | not yet |
| [#18](https://github.com/BlueRival/garm/issues/18) | The dashboard shows the capacity of scale sets | not yet |
| [#19](https://github.com/BlueRival/garm/issues/19) | The page of a runner shows the name of its scale set | not yet |
| [#30](https://github.com/BlueRival/garm/issues/30) | The list of runners shows the whole name, and pages below a menu entry mark it | not yet |

The build and release files of this fork ([#5](https://github.com/BlueRival/garm/issues/5)) are `.github/workflows/bluerival.yml`, `.github/workflows/upstream-release.yml` and `scripts/bluerival-build.sh`. They stay here and are not offered.

The line `toolchain` in `go.mod` ([#23](https://github.com/BlueRival/garm/issues/23)) names the Go release that builds this fork. Move it to the newest one when the check for known vulnerabilities fails, or when upstream moves to a newer Go.
