# cgroups v2

ForgeBox uses the unified hierarchy under `/sys/fs/cgroup`. It attempts to create a `forgebox` parent and a per-container child, enables the CPU, memory, and pids controllers, then writes configured values to `memory.max`, `cpu.max`, and `pids.max`. The process is added to `cgroup.procs` before the child proceeds to workload `exec`.

CPU input is a percentage of one CPU. `cpu.max` uses a 100,000 microsecond period and a quota of percentage × 1,000 microseconds. A 50% limit becomes `50000 100000`. Memory is an absolute byte ceiling. A zero limit leaves that controller unlimited. PID maximum limits tasks in the group.

`stats` reads `memory.current`, `cpu.stat` `usage_usec`, and `pids.current`; configured maxima are separate from measured current usage. CPU output is cumulative CPU time, not a calculated percent. The dashboard currently displays configured allocation metadata and system compatibility; it does not fabricate live utilization charts.

Most Ubuntu systems do not let an ordinary process create arbitrary cgroups at the hierarchy root. Configure a delegated subtree for the service user or run with appropriate administrative privileges on a disposable VM. Controller files are kernel interfaces; read-only mounts, missing controllers, cgroup namespace policy, or parent ownership can reject configuration. Cleanup removes an empty group after a foreground process exits or is stopped.
