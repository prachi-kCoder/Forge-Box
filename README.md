# ForgeBox 🚀

> A lightweight container runtime built from scratch in Go using Linux kernel primitives.

ForgeBox demonstrates how modern container technologies such as Docker, containerd, and runc are built under the hood. Instead of relying on existing container engines, ForgeBox directly implements process isolation, filesystem virtualization, resource control, and container lifecycle management using Linux namespaces, cgroups v2, `pivot_root`, capabilities, and seccomp.

This project was designed as a deep exploration of Linux internals, operating systems, and container runtime architecture.

---

## Key Highlights

✅ User, PID, UTS, Mount, and IPC namespaces

✅ Root filesystem isolation using `pivot_root`

✅ cgroups v2 resource limits (CPU, Memory, PID)

✅ User namespace UID/GID mapping

✅ Capability dropping and configurable seccomp filtering

✅ Persistent container metadata and runtime logs

✅ Embedded Runtime Dashboard with JSON API

✅ Container lifecycle management (`create`, `start`, `stop`, `restart`, `rm`)

✅ Real-time resource monitoring via cgroup metrics

✅ Bounded command execution inside running containers

---

## Why ForgeBox?

Most developers use containers every day but rarely see the mechanisms behind them.

ForgeBox was built to answer questions such as:

- How does Docker isolate processes?
- What happens after `docker run ubuntu bash`?
- How does a runtime become PID 1?
- How are CPU and memory constraints enforced?
- How does filesystem isolation work?
- What role do namespaces and cgroups play?

The project recreates those building blocks directly using Linux kernel APIs rather than wrapping existing container runtimes.

---

## Current Capabilities

| Area | Status |
|--------|--------|
| Container Lifecycle (`create`, `run`, `start`, `stop`, `restart`, `rm`) | ✅ |
| Namespace Isolation | ✅ |
| Root Filesystem Isolation | ✅ |
| User Namespace Mapping | ✅ |
| cgroups v2 | ✅ |
| Capability Reduction | ✅ |
| Seccomp Filtering | ✅ |
| Runtime Dashboard | ✅ |
| Logs & Metadata Persistence | ✅ |
| Container Statistics | ✅ |
| Network Namespaces | ❌ |
| Virtual Networking (Bridge/Veth) | ❌ |
| Interactive PTY Management | ❌ |
| Historical Event Persistence | ❌ |

---

## Architecture

```text
                     ┌──────────────┐
                     │ ForgeBox CLI │
                     └──────┬───────┘
                            │
                            ▼
                  ┌───────────────────┐
                  │ Runtime Controller │
                  └─────────┬─────────┘
                            │
            ┌───────────────┼───────────────┐
            │               │               │
            ▼               ▼               ▼

        Namespaces      cgroups v2      Metadata

            │               │               │
            └───────────────┼───────────────┘
                            ▼

                  Internal Init Process

                            │

                 Mount Setup + pivot_root

                            │

                         PID 1

                            │

                    User Application
```

---

## Container Startup Workflow

```text
forgebox start demo

      │
      ▼

Create Namespaces
(CLONE_NEWUSER,
 CLONE_NEWPID,
 CLONE_NEWNS,
 CLONE_NEWUTS,
 CLONE_NEWIPC)

      │
      ▼

Map Container Root User

      │
      ▼

Configure cgroups v2

      │
      ▼

pivot_root()

      │
      ▼

Mount /proc

      │
      ▼

Apply Capability & Seccomp Policies

      │
      ▼

Launch Application as PID 1
```

---

## Technical Concepts Demonstrated

### Linux Kernel Features

- User Namespaces
- PID Namespaces
- Mount Namespaces
- UTS Namespaces
- IPC Namespaces
- cgroups v2
- Mount Propagation
- `pivot_root`
- `/proc` filesystem
- Linux Capabilities
- Seccomp
- Signal Handling
- Process Reaping

### Systems Engineering

- Process lifecycle management
- Runtime state persistence
- Privilege separation
- Resource accounting
- Filesystem virtualization
- Container supervision
- Embedded API design

---

## Recruiter Takeaways

ForgeBox demonstrates hands-on experience with:

- Operating Systems
- Linux Internals
- Systems Programming
- Container Runtime Architecture
- Go Backend Development
- Process Isolation
- Resource Management
- Cloud-Native Infrastructure Concepts
- Low-Level Security Mechanisms

The project implements many of the same fundamental Linux primitives used by Docker, runc, containerd, Kubernetes runtimes, and modern cloud-native platforms.