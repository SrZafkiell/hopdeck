# Contributing to Hopdeck

Thank you for your interest. Hopdeck is the first tool of
[Clouddecks](https://github.com/SrZafkiell/clouddecks), built in public by one
maintainer, and the way the work is planned and tracked is part of the project. This
page explains the rules that every repository of Clouddecks follows.

## Where the work is

- The plan of every module is in [clouddecks/docs/plan](https://github.com/SrZafkiell/clouddecks/tree/main/docs/plan), the overview and the decisions
  in [clouddecks/docs/PLAN.md](https://github.com/SrZafkiell/clouddecks/blob/main/docs/PLAN.md), and the risks in [clouddecks/docs/RISKS.md](https://github.com/SrZafkiell/clouddecks/blob/main/docs/RISKS.md).
- The work is tracked on one public board across the repositories:
  https://github.com/users/SrZafkiell/projects/3. [clouddecks/docs/BOARD.md](https://github.com/SrZafkiell/clouddecks/blob/main/docs/BOARD.md)
  explains how to read it.
- Each piece of work is a step: an issue in the repository that does the work, closed by
  one pull request.

Before you start on something larger than a typo, open an issue or comment on the step,
so that the work fits the plan. A new issue starts from a form: a feature, a bug, a spike
or a decision. Every pull request names an issue, so a small fix needs one too; a few
short answers in the form are enough.

## Development setup

You need:

- Go 1.26 or newer. The toolchain line of `go.mod` pins go1.27.4, and Go downloads that
  release by itself when yours is older.
- Node.js 22.23.4 (the version in `.nvmrc`) with npm.
- [Task](https://taskfile.dev) and Python 3 with pre-commit
  (`python -m pip install --user pre-commit`).
- On Windows, the WebView2 runtime, which Windows 11 includes.
- A C compiler, which the race detector of the tests is built with. On Windows, GCC:
  `winget install -e --id BrechtSanders.WinLibs.POSIX.UCRT`, then a new terminal. On
  Linux, gcc and the libraries the window is built against: on Debian and Ubuntu,
  `libgtk-4-dev`, `libwebkitgtk-6.0-dev` and `pkg-config`.

Once per clone:

```
task setup
```

It installs the pinned Wails CLI and the front-end packages, checks that Go, Node and the
Wails CLI match the pinned versions, and installs the git hooks.

Day to day:

| Command | What it does |
|---|---|
| `task dev` | Opens the app window with live reload |
| `task lint` | gofmt check, go vet, TypeScript type check, Prettier check |
| `task test` | Runs the Go tests with the race detector and prints their coverage, then the component tests of the window |
| `task format` | Rewrites the Go and front-end files with gofmt and Prettier |
| `task build` | Builds one executable in `bin/` |
| `task versions` | Compares Go, Node and the Wails CLI with the pinned versions |

The git hooks run gofmt, Prettier, gitleaks and a few hygiene checks on every commit.
Run them on every file with `python -m pre_commit run --all-files`.

`task test` and CI run the same command, `go run ./tools/gotest`, on Windows and on
Linux. It fails when a test fails, when the race detector finds a race, and when the
tests run less of the code than the floor in `tools/gotest/main.go`. One of the tests
holds the rule of the stack decision: no package under `internal/` is built from the
window framework.

The component tests of the window (`task test:frontend`, or `npm test` in `frontend`)
render it with Vitest and Testing Library against a mocked Go side: they replace the
generated bindings and the Wails runtime, the two ways the window reaches Go. The
bindings must have been generated once (`task test:frontend` does it). CI also checks
the types, the formatting and the production build of the window.

## Never put real account data anywhere

Issues, pull requests, commits, fixtures, test data, screenshots, recordings and logs
never contain a real AWS account ID, access key, instance ID, host name, IP address or
ARN. Use the documented examples:

| What | Example |
|---|---|
| Account ID | `123456789012` |
| Access key ID | `AKIAIOSFODNN7EXAMPLE` |
| Instance ID | `i-1234567890abcdef0` |
| Host name | `db.example.internal` |
| IP address | `192.0.2.10`, or another address of 192.0.2.0/24, 198.51.100.0/24 or 203.0.113.0/24 |
| Access portal | `example.awsapps.com` |

Mask the account ID on screen before you take a screenshot. A CI check refuses what looks
real and is not one of the examples: an account ID, an access key ID, an instance or
other resource ID, an address, and a host name that AWS gives to one account's resource.
[How the checks work](https://github.com/SrZafkiell/clouddecks/blob/main/docs/ci/README.md)
says what each one reads and how to allow a value that only looks real.

Security problems are reported privately; see [SECURITY.md](SECURITY.md).

## Branches, commits and pull requests

- Branch names: `<type>/<issue>-<short-name>` with one of the commit types below and a
  short name of lower-case letters, digits and single hyphens, for example
  `chore/8-repository-files`. For an issue of another Clouddecks repository the
  repository's name comes first: `ci/clouddecks-22-shared-gates`.
- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/):
  `type(scope): subject`, with a subject of at most 72 characters and a body that
  explains why. The types are `feat`, `fix`, `docs`, `chore`, `ci`, `test`, `refactor`,
  `perf`, `build` and `revert`.
- One concern per commit: a fix, a feature, a generated file and a documentation sweep
  are separate commits, even in one pull request.
- Commits are signed (see [Signing your commits](#signing-your-commits)). `main` accepts
  only signed commits through a pull request, and pull requests are merged with a merge
  commit, so the signed commits stay on `main`.
- Commits carry your GitHub noreply address, never a private or work address: a public
  history cannot be taken back. GitHub shows the address under Settings, Emails, "Keep my
  email addresses private". CI refuses a commit with another address.
- A pull request names its step in its body, on a line that holds nothing else:
  `Closes #N` when it finishes the step, `Refs #N` when it does not, and
  `Closes SrZafkiell/clouddecks#N` for an issue of another repository. It has one type
  label, and the area label and the milestone of its step. Its template lists the
  [definition of done](#definition-of-done) as boxes to tick. CI checks all of this, and
  that the issue exists. The maintainer sets the labels and the milestone of a pull
  request from a fork.
- Words such as `fixes #N` close an issue when the pull request is merged: in its body,
  in its title and in a commit message, also inside code or a comment. Use them only for
  an issue that a `Closes` line names.
- Everything written to the repositories is plain ASCII: code, comments, documentation,
  commit messages and pull request text. CI checks it.

## Signing your commits

`main` accepts only signed commits. Git can sign with an SSH key, and the key can be the
one you already use for GitHub or a new one used only for signing:

```
ssh-keygen -t ed25519 -C "git commit signing" -f ~/.ssh/id_ed25519_signing
git config gpg.format ssh
git config user.signingkey ~/.ssh/id_ed25519_signing.pub
git config commit.gpgsign true
git config tag.gpgsign true
```

Then add the public key on GitHub as a signing key (Settings, SSH and GPG keys, New SSH
key, key type "Signing Key"). Your commits show as Verified when the commit email is one
of the verified emails of your account; the noreply address counts.

A key with a passphrase is loaded into an SSH agent once, so Git can sign without asking.
On Windows, use the agent that comes with Windows (the OpenSSH Authentication Agent
service) and point Git at the matching tool:
`git config gpg.ssh.program C:/Windows/System32/OpenSSH/ssh-keygen.exe`.

To check signatures locally, list the keys you trust in an allowed signers file and run
`git log --show-signature`:

```
git config gpg.ssh.allowedSignersFile ~/.ssh/allowed_signers
```

## Definition of done

A step is done when its "Done when" holds and:

- the tests pass, including the negative tests of anything that handles a credential or
  reads a deck file (what must be refused, and what must never be written);
- the documentation is updated;
- a decision record is written in [clouddecks/docs/adr](https://github.com/SrZafkiell/clouddecks/tree/main/docs/adr)
  if a decision was made (this repository keeps none of its own);
- the threat model and the risk register of Clouddecks are updated if a trust boundary or a risk changed;
- the published results are updated if a measured number changed.

The pull request template repeats these lines as boxes, with one more for the rule
about real account data. Tick each one that is true of the pull request: CI refuses a
pull request with a line missing or not ticked.

## License

By contributing, you agree that your contributions are licensed under the Apache
License, Version 2.0, the license of this repository.

Everyone taking part follows the [Code of Conduct](CODE_OF_CONDUCT.md).
