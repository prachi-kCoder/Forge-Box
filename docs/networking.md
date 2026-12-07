# Networking status and test plan

Container network namespaces, veth pairs, bridge setup, addressing, routes, and cleanup are **not implemented**. ForgeBox does not change host networking and does not claim network isolation. Current containers share the host network namespace.

The intended future design is an explicit administrator-managed bridge and per-container veth pair, created only after a dedicated confirmation flow and removed on teardown. It must never rewrite host routes or firewall policy implicitly. Before that module ships, test network namespace and bridge experiments manually in a disposable Ubuntu VM; no ForgeBox setup script creates host interfaces today. Standard WSL2 networking may prevent these operations even when a namespace handle is visible.
