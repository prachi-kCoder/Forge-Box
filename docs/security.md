# Security model and limitations

ForgeBox is an educational runtime and is not a production-secure sandbox. Namespace and rootfs isolation are real kernel operations, but they do not make a workload safe by themselves.

Implemented: PID/UTS/mount/IPC/user namespaces, a one-ID UID/GID map, private mount propagation, non-recursive rootfs bind, `pivot_root`, proc mount, rootfs path canonicalization, resource-limit validation, cgroup placement before workload execution, capability bounding/effective set reduction, locked `SECBIT_NOROOT`, `no_new_privs`, and a default seccomp filter synchronized across Go runtime threads. The profile denies mount and namespace changes, ptrace, kernel module and reboot operations, BPF, keyring operations, `io_uring`, and related escape-sensitive calls. Additional syscall names can be denied with `--seccomp-deny syscall1,syscall2`; the local API accepts the same `seccomp_deny` list. Commands are passed as argv, never through a shell string.

Missing: LSM policy, device policy, network isolation, read-only mounts, safe arbitrary `exec`, image signature/ownership validation, daemon privilege separation, authenticated API, and adversarial security testing. The denylist is not an allowlist, and syscall policy is not a substitute for complete kernel security review. Workloads map to the launcher's host UID/GID; if ForgeBox is launched directly as host root, that mapping is host root. Do not run untrusted workloads and do not expose the dashboard remotely.

Rootfs trees and state metadata must be writable only by trusted operators. A malicious rootfs may contain unexpected binaries or libraries. The current runtime does not claim escape resistance.
