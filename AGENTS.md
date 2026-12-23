# inari-api — Agent Guide

The compatibility contract for Inari: protobuf definitions (agent EventStream protocol, plugin contract) + OpenAPI specs, with generated Go/TS clients (plan §6 #5).

Stack: Buf, protoc (connect/gRPC), oapi-codegen; generated Go + TypeScript clients

## Key architecture constraints
- This repo is the **cross-repo contract**: server, agent, cli, and plugins pin its versioned packages; CI runs contract/breaking-change tests (buf breaking) (§6, §10).
- Agent protocol: bidirectional gRPC stream, CloudEvents-style envelope (eventid/resourceid, type, payload) (§4.3).
- Plugin contract: versioned gRPC (hashicorp go-plugin model) (§5.8).
- Tunnel source/generated output is v2-only; preserve ordered multi-valued headers and protocol tests. Backend/UI extension declarations are mandatory, with requested-kind `contract_required` preceding whole-object semantic validation.
- ADR-0019 permits only the one-time `proto/inari/tunnel/v1` deletion through a path-scoped Buf `breaking.ignore`. W6 removes the exception and reruns the unmodified gate; every retained package remains protected.
- Conventional Commits + SemVer tags; breaking proto changes require a new package version (v1 → v2), never in-place edits.

## Conventions
- Conventional Commits; SemVer releases; container images/artifacts cosign-signed (once CI exists).
- Releases are automated via release-please in PR-only mode (see docs/release.md): `release-please.yml` opens/updates the Release PR on push to main (version bump + CHANGELOG.md, nothing else) → maintainer merges → `release.yml` creates tag `vX.Y.Z` + GitHub Release and runs publish (npm TS client; Go module via the tag). Never hand-create tags/Releases or edit the manifest.
- Breaking proto change: mark the commit `!` (major bump) AND cut a new proto package version (v1 → v2), never in-place edits; `buf breaking` gates every PR.
- Write tests for new behavior; keep changes minimal and focused.
- Canonical architecture & development plan: https://github.com/7K-Inari/inari-docs/blob/main/docs/architecture/inari-platform-plan.md (section references below point into it).

## Platform design principles (apply everywhere)
1. Tenant-aware to the core — every object carries a tenant ID; every API decision is tenant-scoped.
2. Zero tenant credentials on the hub — no tenant kubeconfigs or cloud keys in the control plane.
3. Pull, never push — agents dial out; the control plane never initiates connections into tenant networks.
4. Desired state, eventually reconciled — GitOps/CR-based mutations, not imperative RPCs.
5. The catalog is a projection of reality — capabilities are discovered, not declared.
6. Small kernel, everything else extension.
7. Modular monolith first — strict internal module boundaries.
