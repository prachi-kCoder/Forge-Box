# Filesystem isolation

ForgeBox expects an existing directory containing a usable Linux root filesystem. It bind-mounts that directory (without recursively importing nested host mounts) inside a new mount namespace, pivots the child into the tree with `pivot_root`, detaches the old root, and mounts a fresh proc filesystem at `/proc`. The old host root is not retained as a reachable path in the container mount tree.

Mount operations run with propagation set to private to avoid propagating container mounts back to the host. The rootfs must be controlled by the operator; this prototype does not implement layered images, mount allowlists, device policy, or a read-only rootfs.

Run `sudo bash scripts/prepare-rootfs.sh ./rootfs noble` after installing `debootstrap`. Rootfs creation is explicit and may write many files. ForgeBox itself never downloads an image. The temporary `/.forgebox-oldroot` name is reserved and must not exist in the rootfs before starting.
