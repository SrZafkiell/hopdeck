# Spike M04-01: a Session Manager port forward from Go

Step M04-01 of the plan, issue #25. This is a time-boxed prototype, not part of the app.
It answers one question for the decision of step M04-02: how can Hopdeck run the data
channel of a Session Manager port forward, the half that the AWS SDK does not cover,
without anything else installed?

## Result

Every variant opened a working tunnel. Only the two that run each session in a process
of its own survive the end of a session. The plugin's session code ends its process with
`os.Exit` when a session ends, so inside the app it ends the app.

| Variant | Where the session runs | Tunnel | Usable after | Memory of one tunnel | When the session ends |
|---|---|---|---|---|---|
| a | the plugin's Go packages, inside the app | worked | 2.6 s | inside the app | the whole app ends |
| b | a third-party client, `ssm-session-client` v1.0.0, inside the app | worked | 1.9 s | inside the app | the whole app ends |
| c | the `session-manager-plugin` program, one process per tunnel (the fallback) | worked, two at once | 2.9 s, both | 19.2 MB working set, 49.8 MB private | the process exits with code 0 after 0.3 s; the app keeps running |
| d | the app's own executable started again as a worker, one per tunnel, running the plugin's entry point | worked, two at once | 2.9 s | 24.5 MB working set, 53.7 MB private | the worker exits with code 0 after 0.3 s; the app keeps running |

"Usable after" runs from the StartSession request to the first bytes of the server's
greeting through the local port. "Private" is the memory only that process uses;
"working set" is what it holds in RAM, shared pages such as the program file included.
For comparison, the harness itself, with no session inside, held 23 to 25 MB of working
set.

Two later runs of variant d gave both tunnels 2.7 to 2.9 s, the second of them with
neither the AWS CLI nor the plugin program reachable (see
[Two more runs of variant d](#two-more-runs-of-variant-d)).

The recommendation for M04-02 is variant d. The reasons are at the end of this report.

## How it was run

- On 2026-12-01, on Windows 11 with Go 1.27.4 (windows/amd64). Every build used
  `-trimpath -ldflags="-s -w"`.
- The target was a real EC2 instance managed by Session Manager. The harness used the
  document AWS-StartPortForwardingSessionToRemoteHost to reach a private database port
  behind it. The account, region, instance, host and profile stay out of the repository:
  the harness reads them from a local file and never prints them, and it prints session
  IDs as `<redacted>`.
- Credentials came from an IAM Identity Center profile, signed in beforehand.
- The probe opens the local port and reads only the first packet the server sends (a
  MySQL server sends its greeting before any login). It never logs in. The harness ended
  every session it opened with TerminateSession.
- Before the real runs, every mode ran against a local fake SSM endpoint with the example
  values of [example.json](example.json). That check confirmed that every session the
  harness opens is ended and that nothing private is printed.
- The real runs went in the order d, c, b, a. The first run found a defect in the
  harness: it probed the two tunnels one after the other, so the time of tunnel 2 in run
  d (7.0 s) included about 4 s of checks on tunnel 1. The defect was fixed before run c,
  which probed both tunnels at once. Tunnel 1's time in run d (2.9 s) was not affected.
- Two more runs of variant d followed on the same day, with the fixed harness. They are
  described after the output of the first four.

## What each run printed

This is the output of each run. The byte count of the server greeting has been removed.

Variant d, two tunnels:

```
spike M04-01, mode d, two tunnels, this program 13.2 MB
each tunnel runs in: worker (this program)
tunnel 1: usable 2.9 s after the StartSession request; MySQL greeting: true; the port answers on loopback only; its process: 53.7 MB private, 24.5 MB working set
tunnel 2: usable 7.0 s after the StartSession request; MySQL greeting: true; the port answers on loopback only; its process: 53.5 MB private, 24.3 MB working set
tunnel 1 again, with both open: MySQL greeting: true
tunnel 2 again, with both open: MySQL greeting: true
this program, the app: 54.8 MB private, 25.4 MB working set
tunnel 1: TerminateSession sent; its process ended 0.3 s later, exit code 0
tunnel 2: TerminateSession sent; its process ended 0.3 s later, exit code 0
this program is still running after every session ended: yes
```

Variant c, two tunnels:

```
spike M04-01, mode c, two tunnels, this program 11.4 MB
each tunnel runs in: session-manager-plugin 10.9 MB
tunnel 1: usable 2.9 s after the StartSession request; MySQL greeting: true; the port answers on loopback only; its process: 49.8 MB private, 19.2 MB working set
tunnel 2: usable 2.9 s after the StartSession request; MySQL greeting: true; the port answers on loopback only; its process: 49.8 MB private, 19.3 MB working set
tunnel 1 again, with both open: MySQL greeting: true
tunnel 2 again, with both open: MySQL greeting: true
this program, the app: 53.0 MB private, 23.2 MB working set
tunnel 1: TerminateSession sent; its process ended 0.3 s later, exit code 0
tunnel 2: TerminateSession sent; its process ended 0.3 s later, exit code 0
this program is still running after every session ended: yes
```

Variant b. The output stops here: the process ended.

```
spike M04-01, mode b, one tunnel, this program 13.3 MB
  app heartbeat 1 s
  plugin: Starting session with SessionId: <redacted>
  plugin: Port 62702 opened for sessionId <redacted>.
  plugin: Waiting for connections...
  plugin: Connection accepted for session [<redacted>]
  app heartbeat 2 s
  app heartbeat 3 s
  app heartbeat 4 s
  app heartbeat 5 s
tunnel: usable 1.9 s after the StartSession request; MySQL greeting: true; the port answers on loopback only
this program, the app with the session inside: 54.7 MB private, 25.1 MB working set
sending TerminateSession; the app should keep running for 10 s
  app heartbeat 6 s
  plugin: Exiting session with sessionId: <redacted>.
```

Variant a. The output stops here too: the process ended.

```
spike M04-01, mode a, one tunnel, this program 13.2 MB
  plugin: Starting session with SessionId: <redacted>
  app heartbeat 1 s
  plugin: Port 55367 opened for sessionId <redacted>.
  plugin: Waiting for connections...
  plugin: Connection accepted for session [<redacted>]
  app heartbeat 2 s
  app heartbeat 3 s
  app heartbeat 4 s
  app heartbeat 5 s
tunnel: usable 2.6 s after the StartSession request; MySQL greeting: true; the port answers on loopback only
this program, the app with the session inside: 55.6 MB private, 26.2 MB working set
sending TerminateSession; the app should keep running for 10 s
  plugin: Exiting session with sessionId: <redacted>.
```

## Two more runs of variant d

Both ran with the fixed harness and two tunnels.

The fifth run repeated the first. Both tunnels were usable after 2.9 s, so the 7.0 s of
tunnel 2 in the first run came from the harness defect alone.

The sixth run checked the plan's claim that nothing else needs to be installed. The AWS
CLI and the plugin are installed on this machine, so the run hid them: the program search
path (`PATH`) held only `C:\Windows\System32`, where neither of them is. Both tunnels
worked, usable after 2.7 and 2.9 s. The plugin's install folder stayed on disk, which does
not change the result:

- At the pinned commit, the plugin's code uses that folder for one thing on Windows: it
  looks there for a `seelog.xml` (`log_windows.go`). The folder holds only
  `seelog.xml.template`, so the lookup found nothing, as it would on a machine without
  the plugin. `sessionutil_windows.go` also reads `ProgramFiles`, but never uses it.
- The plugin's code starts no other program and reads no registry key on Windows.
- Variant d never starts the plugin program: the harness looks for it in mode c only.

The run was also meant to point `ProgramFiles` at an empty folder. That cannot be done
from outside the process: Windows sets `ProgramFiles` itself when it starts a process, so
a value set by the parent does not reach the child. This was tried from Git Bash, from
PowerShell and with Go's `os/exec`; an ordinary variable set the same way passed through
each time.

The output of each run follows, again without the byte count of the server greeting.

Variant d, two tunnels, the fifth run:

```
spike M04-01, mode d, two tunnels, this program 13.2 MB
each tunnel runs in: worker (this program)
tunnel 1: usable 2.9 s after the StartSession request; MySQL greeting: true; the port answers on loopback only; its process: 54.1 MB private, 24.8 MB working set
tunnel 2: usable 2.9 s after the StartSession request; MySQL greeting: true; the port answers on loopback only; its process: 53.7 MB private, 24.7 MB working set
tunnel 1 again, with both open: MySQL greeting: true
tunnel 2 again, with both open: MySQL greeting: true
this program, the app: 55.7 MB private, 25.4 MB working set
tunnel 1: TerminateSession sent; its process ended 0.3 s later, exit code 0
tunnel 2: TerminateSession sent; its process ended 0.3 s later, exit code 0
this program is still running after every session ended: yes
```

Variant d, two tunnels, the sixth run. The first two lines come from the script that
started it. A third line of that script is left out: it checked the empty folder, not what
the harness saw.

```
aws on PATH: no
session-manager-plugin on PATH: no
spike M04-01, mode d, two tunnels, this program 13.2 MB
each tunnel runs in: worker (this program)
tunnel 1: usable 2.7 s after the StartSession request; MySQL greeting: true; the port answers on loopback only; its process: 53.6 MB private, 24.4 MB working set
tunnel 2: usable 2.9 s after the StartSession request; MySQL greeting: true; the port answers on loopback only; its process: 53.9 MB private, 25.0 MB working set
tunnel 1 again, with both open: MySQL greeting: true
tunnel 2 again, with both open: MySQL greeting: true
this program, the app: 54.9 MB private, 25.4 MB working set
tunnel 1: TerminateSession sent; its process ended 0.3 s later, exit code 0
tunnel 2: TerminateSession sent; its process ended 0.3 s later, exit code 0
this program is still running after every session ended: yes
```

## Why variants a and b end the app

At the pinned commit `6430675a4403` (release 1.2.896.0), the plugin's session code calls
`os.Exit(0)` in eight places under `src/sessionmanagerplugin/session/`:

- `sessionhandler.go:128`, in `Session.Stop`, which runs when the service closes the
  channel;
- `sessionhandler.go:214`, when a resume attempt is answered with an empty token;
- `portsession/basicportforwarding.go:64`, `portsession/muxportforwarding.go:90` and
  `portsession/standardstreamforwarding.go:45`, when a port session stops;
- `sessionutil/sessionutil_windows.go:95`;
- `shellsession/shellsession_unix.go:59` and `shellsession/shellsession_windows.go:61`.

The third-party client v1.0.0 is now a thin layer over that same code: its
`PortPluginSession` builds a plugin session and calls its `Execute`. So it ends the
process the same way. Running either one inside the app would need a fork of the
plugin's code, kept in step with AWS by hand.

## Size

| Build | Bytes | MB |
|---|---|---|
| harness without the plugin code (variant c, which needs the plugin program) | 11,436,544 | 11.4 |
| harness with the plugin code (variants a and d) | 13,229,568 | 13.2 |
| harness with the plugin code and the third-party client (variant b) | 13,326,336 | 13.3 |
| `session-manager-plugin.exe` 1.2.814.0, shipped beside the app in variant c | 10,865,888 | 10.9 |

The plugin code adds 1.79 MB to the executable (1,793,024 bytes) and 14 modules. The
third-party client adds another 0.10 MB (96,768 bytes) and 5 modules. Shipping the plugin
program instead adds a second executable of 10.9 MB.

## Licenses

These are all the modules linked into the builds. Each license was read from the license
file at the root of the module, in the module cache, on 2026-12-01. Nothing is copyleft.

| License | Modules |
|---|---|
| Apache-2.0, with a NOTICE file to carry | `aws/session-manager-plugin`, `aws/aws-sdk-go-v2` (the root module carries the NOTICE; 15 submodules are linked), `aws/smithy-go`, `go.yaml.in/yaml/v3` |
| Apache-2.0 | `puzpuzpuz/xsync/v4` |
| MIT | `twinj/uuid`, `xtaci/smux`, `pion/transport/v5`, `stretchr/testify`, `stretchr/objx`; in variant b also `mmmorris1975/ssm-session-client` |
| BSD-3-Clause | `cihub/seelog`, `fsnotify/fsnotify`, `golang.org/x/sync`, `golang.org/x/sys`; in variant b also `google/uuid`, `golang.org/x/crypto`, `golang.org/x/term` |
| BSD-2-Clause | `gorilla/websocket` |

Variants a and d ship the plugin's code. Variant c ships the plugin program, which also
comes with its own `THIRD-PARTY` file. Either way, the release carries the plugin's
LICENSE and NOTICE (Apache-2.0, section 4).

## Maintenance state

This was checked on 2026-12-01 with the GitHub API and in the module cache.

- `aws/session-manager-plugin` is maintained by AWS and not archived. Its latest release
  is 1.2.896.0, from 2026-10-10, and it has 84 open issues. It has no `go.mod`: AWS
  builds it in GOPATH mode with vendored copies of its dependencies (`makefile`,
  `GO111MODULE=auto`). Its release tags, such as `1.2.896.0`, are not valid Go module
  versions, so Go code can import it only at a commit (a pseudo-version), and every
  update is a manual step. The importing module also picks the versions of the plugin's
  dependencies itself.
- The plugin's dependencies, as resolved here:
  - `xtaci/smux` is active (last push 2026-11-22), and so is `fsnotify` (2026-05-11).
  - `gorilla/websocket` was last pushed on 2025-03-19. See the vulnerabilities below.
  - `cihub/seelog` was last pushed on 2019-03-04.
  - `twinj/uuid`'s repository is gone: GitHub answers 404. The Go module proxy still
    serves it, and `go.sum` pins its content. The plugin needs the 2015 commit
    `89173bcdda19`, because it calls `uuid.SwitchFormat(uuid.CleanHyphen)` and
    `CleanHyphen` no longer exists in v1.0.0.
  - The plugin's `log` package imports testify's `mock` package outside its tests. That
    links `stretchr/testify`, `stretchr/objx` and `go.yaml.in/yaml/v3` into any program
    that embeds the plugin's code.
- `mmmorris1975/ssm-session-client` is MIT-licensed and not archived. It published
  v1.0.0 on 2026-10-19, which is also its last push, and it has 4 open issues. The
  v1.0.0 commits removed its own data channel code ("remove unmaintained datachannel
  code") and call the plugin's code instead. On top of that code it adds an EC2 target
  resolver and the SDK wiring.

## Known vulnerabilities

Both builds were scanned with `govulncheck` v1.10.0 in binary mode, on 2026-12-01.

- `session-manager-plugin.exe` 1.2.814.0, the version installed on the test machine, was
  built with go1.26.2. Its build info has no module list (a GOPATH build), so its other
  dependencies cannot be checked from the binary at all. Govulncheck reports 36 known
  vulnerabilities of the Go standard library in it, each fixed in a later Go 1.26 patch
  release. Its build info also shows the default settings of an old Go release, among
  them `tls3des=1`, `tlsrsakex=1` and `tlsmlkem=0`: 3DES and RSA key exchange still
  offered, and no post-quantum key exchange. The newest release, 1.2.896.0, was not
  scanned; it is built the same way (the `makefile` at the pinned commit).
- The variant d build (`spike.exe`) was built with Go 1.27.4 and has a full module list.
  Govulncheck reports one known vulnerability: GO-2026-6278 in `gorilla/websocket`
  v1.5.3, where the WebSocket mask key comes from a weak random source. The fix exists
  only as an untagged commit (`v1.5.4-0.20240701034025-d67f41855da4`), which a Go module
  can pin.

## Other findings for the tunnel engine (M04-03)

- The StartSession answer, with its token, reaches the plugin code through an
  environment variable whose name starts with `AWS_SSM_START_SESSION_RESPONSE`. The code
  reads it and removes it (`session.go:173`), so the token never appears on a command
  line.
- The listener opens on `localhost` (`basicportforwarding.go:153`,
  `muxportforwarding.go:245`). Here it answered on the loopback address only: the
  harness found no answer on the computer's other addresses. The engine should still
  check this itself, as the design note asks for 127.0.0.1 only.
- Logging is off by default (`minlevel="off"`). A `seelog.xml` found next to the running
  executable, or else in `%ProgramFiles%\Amazon\SessionManagerPlugin`, replaces that
  configuration (`log_windows.go`). No run wrote a log file. In variant d, Hopdeck must
  not ship a `seelog.xml`, and a `seelog.xml` that an administrator puts in the plugin's
  folder would configure Hopdeck's workers too.
- With no `seelog.xml` next to the executable, the code also watches the plugin's folder
  while a session runs, and loads a `seelog.xml` that appears there later (`log.go:127`,
  `config_watcher.go:51`). The worker's environment cannot move that folder, as the sixth
  run found. The worker can move it in code: the folder comes from the exported variable
  `EnvProgramFiles` of the plugin's `log` package, which the code reads when the entry
  point starts its logger (`session.go:149`). A worker that sets it first to a folder
  Hopdeck owns keeps both the lookup and the watcher out of the plugin's folder. An
  offline check confirmed it: with the variable set first, a `seelog.xml` in the chosen
  folder configured the entry point's logging; without it, the code looked in the
  plugin's folder. An empty value would not do, because the path would then be relative
  to the worker's current folder.
- The exit code does not tell a failed start from a normal end. The plugin's entry point
  returns nothing, and the plugin program's `main` only calls it, so neither the program
  nor a worker exits with an error code when a session cannot start. In the offline
  check, a worker that printed "Cannot perform start session" exited with code 0. The
  engine has to judge a tunnel by its port and by the worker's output.
- Since release 1.2.889.0, the code refuses a stream URL whose host is not an AWS
  Session Manager endpoint (`session.go:291`). The environment variable
  `AWS_SSM_PLUGIN_ADDITIONAL_STREAM_HOSTS` widens that list, so the engine should start
  its workers with an environment it controls.
- Unless `SSM_PLUGIN_SKIP_CLIENT_CONFIGURE` is `true`, the code loads AWS credentials
  itself when the stream URL is not presigned, to sign the connection
  (`sessionhandler.go:44`). A worker therefore needs the same profile as the app; the
  harness passes it as the plugin's profile argument.
- TerminateSession ended the worker or plugin process within 0.3 s in every run.
- A worker is a whole process, about 24 MB of working set per tunnel in the harness. In
  Hopdeck, the worker has to branch off at the very start of `main`, before the window
  starts, to keep the cost close to that.

## The fallback, tried once

Variant c, the `session-manager-plugin` program shipped next to the app, worked with two
tunnels at once: 2.9 s each, 19.2 MB of working set per process, and each process exited
0.3 s after its session ended. Its costs:

- a second executable of 10.9 MB to ship and keep current. It carries AWS's own
  signature (Authenticode, valid and timestamped, checked on the 1.2.814.0 copy), so it
  is not signed with the app;
- AWS's build, with no module list to scan and the old default settings shown above;
- AWS's release cadence for every fix in it.

## Recommendation for M04-02

Variant d: one executable, with one worker process per tunnel. Its strengths:

- Nothing else to install or ship.
- The end of a session ends only its own worker.
- The plugin's code is built with Hopdeck's own Go toolchain and module list, so the
  vulnerability scan, the dependency updates of its tagged modules and the SBOM all see
  it.
- The plugin's latest fixes come with the pinned commit, such as port forwards that
  survive a WebSocket reconnection (release 1.2.835.0, newer than the plugin installed
  here).

Its costs:

- Hopdeck picks the plugin's dependency versions itself.
- `twinj/uuid` has lost its repository, and `seelog` is unmaintained.
- Every update of the plugin's code is a manual step at a new commit.
- `gorilla/websocket` needs a commit pin for GO-2026-6278.

Variant c stays available as the fallback, as the plan intended.

## How to run it

The harness is a module of its own, apart from the app.

```
go build -trimpath -ldflags="-s -w" -o bin/spike.exe .
go build -trimpath -ldflags="-s -w" -tags noplugin -o bin/spike-noplugin.exe .
go build -trimpath -ldflags="-s -w" -tags thirdparty -o bin/spike-client.exe .
```

Variant c also needs `session-manager-plugin.exe`, copied into `bin/` from an installed
plugin, or named with `-plugin`. The target file has the fields of
[example.json](example.json); keep the real one outside the repository.

```
bin/spike.exe -config <file> -mode d -two
bin/spike-noplugin.exe -config <file> -mode c -two
bin/spike-client.exe -config <file> -mode b
bin/spike.exe -config <file> -mode a
```

To repeat the sixth run, start the harness from Git Bash with the search path cut to
Windows' own folder:

```
PATH=/c/Windows/System32 bin/spike.exe -config <file> -mode d -two
```

The profile needs `ssm:StartSession` on the instance and the document, and
`ssm:TerminateSession` on its own sessions. `AWS_ENDPOINT_URL_SSM` points the harness at
another SSM endpoint; the offline check used a local fake.
