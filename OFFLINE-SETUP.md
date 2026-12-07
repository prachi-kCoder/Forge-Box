# ForgeBox offline setup bundle (Windows + WSL2)

This archive targets an existing Ubuntu WSL2 distribution on **x86_64**. It includes the ForgeBox source, Go 1.27.4 Linux toolchain, and an Ubuntu 22.04 Minimal root filesystem. The setup/build path does not use network access. The toolchain and root filesystem archives are SHA-256 checked before use.

## 1. Extract and copy into the Linux filesystem

In Windows, extract `ForgeBox-offline.zip`. Open Ubuntu (WSL), then copy the extracted folder into your Linux home directory. Replace the Windows username below with yours:

```bash
cp -a /mnt/c/Users/visio/Downloads/ForgeBox-offline ~/ForgeBox-offline
cd ~/ForgeBox-offline
```

Keep the project under `~` in WSL instead of `/mnt/c`; Linux builds and root filesystem permissions work more reliably there.

## 2. Run the offline setup

```bash
bash ./setup-offline.sh
```

The script verifies both vendor assets, unpacks the included compiler locally, extracts `rootfs/` (asks for your WSL sudo password to preserve file ownership), and builds `bin/forgebox`. It will keep a non-empty existing `rootfs/` intact and checks that the x86_64 dynamic loader is present; if it reports an incomplete rootfs, use a fresh rootfs directory rather than replacing existing container files. No apt packages or internet access are needed by this setup script.

## 3. Check the Linux host

```bash
sudo ./bin/forgebox doctor
```

ForgeBox needs Linux namespaces, a writable delegated cgroups v2 subtree, and mount permission. WSL2 configurations vary. If `doctor` or a runtime action reports missing kernel access, use an Ubuntu VM with cgroups v2 and the required capabilities.

## 4. Run a container and open the dashboard

In the first Ubuntu terminal, start the dashboard:

```bash
sudo ./bin/forgebox dashboard
```

Open **http://127.0.0.1:8787** in a browser on Windows. In a second Ubuntu terminal, start the container:

```bash
sudo ./bin/forgebox run --name demo --rootfs "$PWD/rootfs" --memory 256m -- /bin/sh
```

At the container shell, try `echo "Hello from a ForgeBox namespace"`, `cat /proc/1/status`, and `exit`. The dashboard should report the running workload and its cgroup counters while it is active. Keep the dashboard and runtime commands under the same account (`sudo`) so they use the same metadata store.

To run a short non-interactive example instead:

```bash
sudo ./bin/forgebox run --name demo --rootfs "$PWD/rootfs" --memory 256m -- /bin/sh -c 'echo ForgeBox-is-running; sleep 20'
```

## 5. Offline and platform notes

- This is an x86_64 Linux runtime bundle, not a Windows executable or a WSL installer. Install/enable WSL2 and an Ubuntu distro before going offline.
- The binary is built locally from the included source and included official Go compiler; the Ubuntu rootfs is for ForgeBox containers, not for installing WSL itself.
- `offline-assets/` contains the original vendor archives and checksums. `OFFLINE-ASSETS.txt` records their source URLs and redistribution notices.
- The dashboard binds to loopback only. It has no remote authentication; leave it on the local machine.
- Networking setup, an interactive PTY, and durable event history are not implemented. The dashboard's single-command shell action requires Linux namespace entry privileges. Do not use ForgeBox as a security boundary for untrusted workloads.

The dashboard provides Create, Start, Stop, Restart, Delete, Inspect, View logs, and Run shell command actions. Container creation saves a configured record; use Start from the container actions to launch it. The create dialog defaults to `/bin/sleep infinity`, leaving the workload available for the dashboard's bounded shell command action. Logs refresh while their detail dialog is open. Shell execution requires the host's util-linux `nsenter`. See [the API reference](docs/api.md) for routes and command limits.

## 6. Update and rebuild

The original sources remain in this folder. After editing, rebuild offline with:

```bash
GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off CGO_ENABLED=0 GOOS=linux GOARCH=amd64 ./.offline-toolchain/go/bin/go build -o ./bin/forgebox ./cmd/forgebox
```

Run the test suite with the bundled toolchain and no module network access:

```bash
GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off ./.offline-toolchain/go/bin/go test ./...
```

The optional cgroup integration test requires an explicitly configured writable test subtree.
