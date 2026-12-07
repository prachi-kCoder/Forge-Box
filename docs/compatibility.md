# ForgeBox host compatibility report

Observed in the development environment on **2026-12-04**. These results describe this WSL instance, not all WSL2 installations.

| Check | Result |
| --- | --- |
| Distribution | Ubuntu 26.04.1 LTS (`resolute`) under WSL2 |
| Kernel / architecture | `6.18.58.1-microsoft-standard-WSL2` / `x86_64` |
| cgroups | Unified cgroups v2 mounted read-write; process path `/non-systemd` |
| Controllers visible | `cpuset cpu io memory hugetlb pids rdma` |
| Namespace handles | PID, UTS, mount, IPC, network, and user namespace handles are visible |
| Namespace creation as ordinary `visio` user | Creating a user namespace and combined user+PID+UTS+mount+IPC+network namespaces succeeded; creating mount, UTS, IPC, PID, or network directly in the initial user namespace failed |
| Namespace creation as WSL guest root | PID, UTS, mount, IPC, user, and network probes all succeeded; effective capabilities include `CAP_SYS_ADMIN` and `CAP_NET_ADMIN` |
| Cgroup delegation as ordinary user | `/sys/fs/cgroup` and `cgroup.subtree_control` are not writable |
| Cgroup controller operation as WSL guest root | Created a temporary cgroup, enabled CPU/memory/pids, wrote `memory.max=67108864`, `cpu.max=50000 100000`, and `pids.max=16`, read counters, attached and killed one temporary process, then removed the probe groups successfully |
| Rootfs `pivot_root` integration | Not exercised: no prepared rootfs was supplied. The root capability and mount-namespace prerequisite are present in the WSL guest root account |
| Go build / tests | Not run: `go` is not installed in this WSL distribution or on the Windows host |
| Network bridge / veth | Not exercised and not implemented by ForgeBox |

### Practical result

This WSL kernel can create the required namespaces as the ordinary user when using the user-namespace mapping path ForgeBox implements. The ordinary user cannot write cgroups at the hierarchy root; use `sudo` for runtime tests in this environment or delegate a cgroup subtree. Running through WSL guest root is distinct from granting Windows host administrator access.

The cgroup probe attached and killed one temporary process inside a temporary cgroup. The rootfs mount and `pivot_root` sequence still needs an end-to-end run against an operator-prepared rootfs. Install Go 1.27+ before running `go test ./...`, `go vet ./...`, and the Linux build. No feature was simulated to produce this report.

Run `forgebox doctor` on the actual runtime account after building. It reports the current process's capabilities and namespace handles, so running it with and without `sudo` will produce different results.
