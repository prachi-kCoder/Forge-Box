# Namespace support

The runtime currently requests `CLONE_NEWPID`, `CLONE_NEWUTS`, `CLONE_NEWNS`, and `CLONE_NEWIPC` when starting its child.

- **PID:** the container's first process becomes PID 1 in its new PID namespace. `/proc` is mounted after entering the new root so process listings reflect that namespace.
- **UTS:** the child sets its namespace hostname from the container name.
- **Mount:** mount propagation is recursively made private before rootfs mounts are changed.
- **IPC:** System V IPC and POSIX message queues are isolated by the kernel namespace.
- **Network:** not yet created. Workloads still see host networking; do not infer network isolation from other namespaces.
- **User:** `CLONE_NEWUSER` creates a user namespace. Go's `SysProcAttr` mapping handshake maps container ID 0 to the launcher's real UID/GID, writes `setgroups=deny` before `gid_map`, and blocks child exec until the parent map writes succeed. `Credential` sets the child to UID/GID 0 inside that map before its first exec, including when ForgeBox is started through `sudo`. Cgroup delegation remains a separate host requirement.

Namespace creation may fail due to host policy, missing capabilities, seccomp policy, or WSL restrictions. ForgeBox reports the syscall failure and does not fall back to a host process. `doctor` only reports visible namespace handles and cannot guarantee namespace creation permission.
