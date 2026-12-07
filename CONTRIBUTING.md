# Contributing

Thanks for helping improve ForgeBox. Keep kernel operations explicit, fail with useful errors, and update the compatibility and security documentation whenever behavior changes.

## Development

Use Go 1.27+ on Linux for the full runtime. `go test ./...` and `go vet ./...` should pass before a change is proposed. Unit tests should not require root. Privileged integration checks belong in a disposable Ubuntu VM and must be clearly marked.

Never silently fall back to host execution when namespace, mount, cgroup, or security setup fails. Do not download or modify rootfs/network configuration implicitly. Avoid adding a dependency on an existing container runtime.

## Change checklist

- Add focused tests for validation and persistence behavior.
- Document kernel requirements, unsupported environments, and cleanup behavior.
- Keep dashboard metrics sourced from real kernel/API data.
- Report a feature as implemented only after a Linux integration check exercises it.
- Do not include credentials, rootfs images, or generated binaries.
