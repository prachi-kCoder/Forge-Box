# Troubleshooting and compatibility

Run `forgebox doctor` on the target machine and keep the output with any bug report. It records kernel release, namespace handles, cgroups v2/controller visibility, architecture, and effective root. This is an observation report, not a guarantee of permission.

| Error | Likely cause | Next step |
| --- | --- | --- |
| operation not permitted creating namespace | missing privilege or host policy | Use a disposable Ubuntu VM with the needed namespace permissions; do not disable host protections casually |
| cgroups v2 not mounted | legacy hierarchy or restricted environment | Boot/use a unified cgroups v2 Ubuntu system |
| create cgroup parent permission denied | no delegated subtree | Delegate CPU, memory, and pids controllers to the service account or run an appropriately privileged disposable test |
| controller unavailable | controller not enabled in the parent hierarchy | Enable it in the delegated parent and confirm it appears in `cgroup.controllers` |
| `fork/exec ... permission denied` while starting namespace init | Go may be reporting a UID/GID map write failure or an executable denied by the filesystem; the message alone does not distinguish them | Use the version with Go's built-in synchronized `UidMappings`/`GidMappings`. Check the full ForgeBox error context and run/build the binary from WSL's Linux filesystem (for example, under `~/ForgeBox-offline`) with executable permission |
| pivot_root or proc mount fails | mount capability/policy, rootfs layout, or unsupported WSL behavior | Verify rootfs and retry on a standard Ubuntu VM |
| WSL operation differs | WSL kernel and configuration limitations | Follow the VM alternative in README; no emulation is used |

The API binds to `127.0.0.1:8787` and rejects non-loopback bind addresses. Stop it with Ctrl-C. The runtime currently has no background supervisor, so after a hard crash or reboot, inspect stale metadata before removing it.
