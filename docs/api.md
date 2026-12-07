# ForgeBox local API

The dashboard and HTTP API bind to loopback. Both `/api/...` and the unprefixed container routes are available; the dashboard uses `/api`.

## Container routes

| Method | Route | Result |
|---|---|---|
| GET | `/containers` | List persisted containers and reconcile process state |
| POST | `/containers` | Create a configured container (state `created`) |
| GET | `/containers/{id}` | Inspect a container |
| POST | `/containers/{id}/start` | Start a created or stopped workload in the background |
| POST | `/containers/{id}/stop` | Send termination, then kill remaining cgroup processes |
| POST | `/containers/{id}/restart` | Stop a running workload, then start it again |
| DELETE | `/containers/{id}` | Delete a created/stopped record |
| GET | `/containers/{id}/stats` | Read cgroup v2 counters |
| GET | `/containers/{id}/logs` | Read the retained output tail |
| POST | `/containers/{id}/exec` | Run one bounded shell command in a running container |
| GET | `/api/system` | Inspect host and kernel readiness |

The `/api/containers...` prefix is an equivalent alias. `{id}` accepts the stored ID or container name.

## Create a container

```json
{
  "name": "demo",
  "rootfs": "/home/user/ForgeBox-offline/rootfs",
  "command": ["/bin/sh", "-c", "sleep 3600"],
  "limits": {"memory_bytes": 268435456, "cpu_percent": 50, "pids": 64}
}
```

Creation persists configuration only. Call the start route separately. The dashboard form exposes memory, CPU, and PID limits and accepts shell-style quotes in command arguments (for example, `/bin/sh -c "sleep 3600"`).

## Execute a command

```json
{"command": "id && hostname && cat /proc/1/status | head"}
```

The endpoint invokes `/bin/sh -lc` inside the container's user, mount, UTS, IPC, network, and PID namespaces and root filesystem. The Linux host needs util-linux `nsenter` and the privileges required to enter the namespaces. The helper is attached to the container's cgroup and applies the container seccomp profile before starting the shell. Each call has a 30-second deadline, a 12 KiB command limit, and 256 KiB output limits per stream. The response contains `stdout`, `stderr`, `exit_code`, and `truncated`. This endpoint runs a single command; it does not provide a PTY or persistent interactive terminal. The CLI's `forgebox exec NAME -- /bin/sh` attaches to the operator's terminal for an interactive shell session.

## Security boundary

The API listens on loopback and checks same-origin headers on browser mutations. It has no user authentication. Treat any local user/process that can reach the dashboard as an operator. ForgeBox is an engineering project, not a security boundary for untrusted workloads; network namespace plumbing is not implemented.
