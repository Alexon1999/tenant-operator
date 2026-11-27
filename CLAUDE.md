# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Overview

Kubebuilder v4 operator (Go module `platform.capgemini.com/tenant-operator`, API group `platform.capgemini.com/v1`) with a single CRD, `Tenant`. For each Tenant the controller provisions a Namespace and a ResourceQuota. [AGENTS.md](AGENTS.md) holds the generic Kubebuilder rules (never edit generated files, never remove `+kubebuilder:scaffold:*` markers, scaffold via `kubebuilder create api/webhook`, logging style) — follow it. The README is mostly scaffold boilerplate (plus a short French command list).

## Commands

```bash
make manifests generate   # after editing api/v1/*_types.go or +kubebuilder markers (CRD, RBAC, deepcopy)
make test                 # manifests+generate+fmt+vet, then unit tests via envtest (real API server + etcd)
make lint / make lint-fix # golangci-lint (custom build, see .custom-gcl.yml)
make run                  # run controller locally against current kubeconfig context
make install              # install CRD into cluster; make deploy IMG=<img> to deploy the manager
make test-e2e             # creates a dedicated Kind cluster, runs ./test/e2e (-tags=e2e), then deletes it
```

Run a single unit test (envtest binaries come from `make setup-envtest`; the Makefile sets `KUBEBUILDER_ASSETS`, so either use the Makefile or export it):

```bash
KUBEBUILDER_ASSETS="$(bin/setup-envtest use -i -p path)" go test ./internal/controller/ -ginkgo.focus "regex of spec text" -v
```

## Architecture

- [api/v1/tenant_types.go](api/v1/tenant_types.go): `Tenant` is **cluster-scoped** (`scope=Cluster`) — no `metadata.namespace`, names unique cluster-wide. Spec: `size` (default `medium`), `storage.size`, `network.isolation` (`strict|open`). Status: `phase`, `ready`, `message` (plain fields, not `metav1.Condition`).
- [internal/controller/tenant_controller.go](internal/controller/tenant_controller.go): `Reconcile` fetches the Tenant (NotFound → no-op), calls `ensureNamespace` (Namespace named after the Tenant) and `ensureQuota` (`tenant-quota` in that namespace), then unconditionally sets status Ready. Both children get a controller owner reference (so deleting the Tenant garbage-collects them), and the controller `Owns()` Namespace and ResourceQuota. Existing Namespaces are not adopted.
- Current limitations worth knowing: the quota is hardcoded (2 CPU / 8Gi memory) and ignores `spec.size`/`storage`/`network`; ensure functions only create (no drift update); status is always set Ready with no failure path; `// TODO: Reconcile Error` markers remain.
- RBAC is generated from `+kubebuilder:rbac` markers on the reconciler (tenants, namespaces, resourcequotas, events) — add a marker when touching new resource types, then `make manifests`.
- [cmd/main.go](cmd/main.go): standard manager setup (metrics, health probes, leader election, webhook cert flags); no webhooks are scaffolded yet.

## Testing

- [internal/controller/tenant_controller_test.go](internal/controller/tenant_controller_test.go): Ginkgo/Gomega specs that call `Reconcile` directly against envtest (`suite_test.go`); spec descriptions are written in French.
- envtest has no garbage collector or namespace deletion, so don't assert on owner-reference cascades there.
- CI: `.github/workflows` runs lint, unit tests and e2e (Kind).
