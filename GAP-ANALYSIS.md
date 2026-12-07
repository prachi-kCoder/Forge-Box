# ForgeBox container lifecycle gap analysis

Reviewed on 2026-12-07. This report describes the repository before the follow-up implementation work.

## Lifecycle trace

1. The dashboard in `internal/webui/` sends a create request from its **New container** dialog to `POST /api/containers` with a name, Linux rootfs path, command, and resource limits.
2. `internal/api/server.go` decodes the request and calls `Runtime.Create`.
3. `internal/runtime/runtime.go` validates the name, command, rootfs directory, limits, and seccomp settings, canonicalizes the rootfs path, and persists an initial `created` record through `internal/store/store.go`.
4. Store records are individual JSON files in `${XDG_CONFIG_HOME:-~/.config}/forgebox/containers` (or `FORGEBOX_STATE_DIR`). Writes use a temporary file and rename. Logs are stored under that directory's `logs/` subdirectory.
5. Dashboard lifecycle controls send `POST /api/containers/{id}/start`, `POST /api/containers/{id}/stop`, and `DELETE /api/containers/{id}`. The UI also calls `GET /api/containers/{id}/logs`, `/stats`, and the per-container GET endpoint for inspection.
6. Runtime start creates a cgroup, re-executes the ForgeBox binary with user/PID/UTS/mount/IPC namespaces, maps the user namespace, attaches the host PID to the cgroup, sends the persisted config over a pipe, then mounts and pivots into the rootfs. It applies the configured seccomp profile and starts the requested process. Stop signals the namespace init, kills remaining cgroup processes, updates metadata, and removes the cgroup.
7. `GET /api/containers` lists persisted records and reconciles dead host PIDs. The browser polls inventory and host status every five seconds and reads cgroup stats for running containers.

## API endpoints found

| Method | Route | Behavior |
|---|---|---|
| GET | `/api/system` | Host/kernel and doctor capability report |
| GET | `/api/containers` | List metadata and reconcile running state |
| POST | `/api/containers` | Validate and persist a created container |
| GET | `/api/containers/{id}` | Inspect one container |
| POST | `/api/containers/{id}/start` | Start detached workload |
| POST | `/api/containers/{id}/stop` | Stop workload and remove cgroup |
| POST | `/api/containers/{id}/restart` | Stop if needed, then start |
| DELETE | `/api/containers/{id}` | Delete stopped/created metadata |
| GET | `/api/containers/{id}/stats` | Read cgroup counters |
| GET | `/api/containers/{id}/logs` | Read bounded persisted output tail |
| GET | `/`, `/style.css`, `/app.js` | Serve embedded dashboard assets |

These routes are intentionally namespaced under `/api`; the unprefixed paths in the request are represented as `/api/containers...` in this application.

## Feature status before changes

### Fully implemented

- Create metadata through the dashboard, API, and CLI.
- Start, stop, restart, inspect, delete stopped records, view logs, and read stats through the API; lifecycle buttons and log/inspect actions are wired in the dashboard.
- Persistent JSON metadata, output logs, rootfs validation, Linux namespaces, cgroups v2 resource settings, pivot-root, and seccomp setup.
- Automatic dashboard inventory refresh every five seconds, with live session CPU/memory samples.
- Loopback-only dashboard/API binding and same-origin checks for mutations.

### Partially implemented / limitations

- **Detached lifecycle state:** start returns after launch, while the dashboard process does not retain a wait/reap path for that direct child. Reconciliation only checks PID liveness; a zombie can look alive. Exit status and cgroup cleanup can therefore be stale or incomplete.
- **Create vs start:** UI creation creates a `created` record; a separate Start action is required. The user flow does not clearly say that creation does not launch the workload.
- **Delete:** safely refuses a `running` record, but the UI labels the action “Delete record” and reports deletion without explaining that running workloads must first be stopped.
- **Refresh/observability:** browser polling and charts work for current session samples; there is no durable event journal or persisted history.
- **Runtime isolation:** current containers share the host network namespace. Networking setup, bridge/veth creation, and network rules are not implemented.
- **Host support:** requires Linux namespace/cgroup privileges; WSL and kernel configuration vary.

### Missing functionality / handlers

- **Execute Shell:** no exec API handler or UI action exists. CLI `exec` explicitly returns “not implemented yet.” Entering namespaces of an already-running container is not implemented.
- No interactive terminal transport (PTY/WebSocket) exists.
- No API to enumerate allowed/prepared rootfs paths; user must enter a Linux path manually.
- The API has no request IDs, durable lifecycle events, or authentication beyond loopback and same-origin restrictions.

### TODO markers and dead code

- No source `TODO`, `FIXME`, or `XXX` markers were found in the Go implementation. Explicit unfinished items are documented in `README.md`, `OFFLINE-SETUP.md`, `docs/networking.md`, and the CLI `exec` placeholder.
- `childSupervisor` in `internal/runtime/children.go` has no callers in the repository. It is dead code and is not the detached host-process supervisor needed by `Runtime.Start`.
- `urlUnescape` in `internal/api/server.go` was an identity wrapper and has been removed.
- The dashboard's `file://` preview dataset and preview-only guards are intentional design-preview behavior, not the live backend.

## Implementation after the baseline report

- Added the exact unprefixed REST routes (`/containers...`) while retaining the existing `/api/containers...` routes used by the dashboard.
- Added `POST /containers/{id}/exec` (and `/api` alias). It runs a shell command through `nsenter`, joins the container namespaces/root, attaches the helper to the container cgroup, and applies the saved seccomp policy. The API caps commands at 12 KiB, execution at 30 seconds, and output at 256 KiB per stream.
- Fixed three startup/exec blockers found in the active WSL install: root launches now map container root to the non-root executable owner when needed; workload binaries execute directly after `pivot_root` instead of re-executing ForgeBox through the container's `/proc`; and `nsenter` no longer receives the unsupported `--fork` option. The exec helper resets its working directory inside the container.
- Added a child-to-parent readiness handshake. Start now waits for namespace setup and successful workload exec before returning `running`, with a bounded startup timeout and a clear early-exit error.
- The dashboard's default command is now `/bin/sleep infinity`, which leaves a created workload running so its **Run shell command** action can be used. Users can still enter a different command for services or one-shot tasks.
- Offline setup now detects an incomplete x86_64 rootfs missing its dynamic loader instead of declaring it ready just because `/bin/sh` exists.
- Added **Run shell command** to running container actions. The dashboard refreshes fleet data every five seconds and refreshes the logs dialog every two seconds. Create now states that it saves a workload and that Start is a separate action.
- Empty inventories now return `[]`, so the frontend can render the first-run empty state. The create form exposes memory, CPU, and PID limits and handles quoted command arguments. Deleting a stopped container removes its saved log files as well.
- Added an interactive terminal-attached `forgebox exec NAME -- /bin/sh` CLI path, using the same namespace helper.
- Detached starts now have a parent wait path that records exit status and removes the cgroup. Process liveness checks recognize zombie processes. Stop, start, and delete transitions share a runtime lock; deletion reconciles and refuses active workloads.
- Replaced the custom post-start `MapRoot` writes and mapped re-exec with Go's built-in UID/GID mapping handshake. Go writes `setgroups=deny` before `gid_map`, blocks child exec until maps succeed, then applies `Credential{Uid: 0, Gid: 0}` inside the mapping. ForgeBox's separate config pipe still gates init until cgroup placement and persisted state are ready.
- Improved the `proc.Start()` failure text because Go reports both mapping errors and executable errors as `fork/exec` failures; the returned context now says the synchronized mapping or child exec failed and suggests checking Linux filesystem execute access.
- Added [API reference](docs/api.md) and updated setup/architecture docs.

## Remaining gaps

- Dashboard command execution is one request/response command rather than a persistent PTY/WebSocket terminal. Interactive shells are available through the CLI.
- util-linux `nsenter` and namespace-entry privileges are required for exec. The dashboard/API must run with sufficient cgroup and namespace privileges.
- A process started detached is supervised only while its originating ForgeBox process remains alive. A parent crash or host reboot can leave stale metadata; there is no long-running daemon or event journal.
- Rootfs paths are entered manually. There is no rootfs browser or image manager.
- Network namespace plumbing, bridge/veth setup, container connectivity, and lifecycle history remain unimplemented. The attached screenshots describe later roadmap phases; those phase items were treated as project context, while implementation followed the explicit lifecycle/API/dashboard request.
- `childSupervisor` in `internal/runtime/children.go` remains unused dead code. It is separate from the new host-side wait path and can be removed during cleanup.

## Validation notes

- Built the active WSL installation from the updated source using its bundled Go 1.27.4 toolchain.
- Repaired the active rootfs from the already bundled Ubuntu archive after confirming its x86_64 loader directories were missing; `setup-offline.sh` now catches this condition on future installs.
- Through the live dashboard REST API, verified create → start → immediate shell command (`id`, `pwd`, PID namespace check) → stop → delete. Start returned only after readiness; the command returned UID/GID 0, `NSpid: 1`, and exit code 0 with empty stderr.
- Started the existing `ubuntu-shell` record and ran a command inside it successfully. It remains `running` in the fleet API.
- Full Go test suite was not run.
