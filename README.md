# inari-api

The compatibility contract for Inari: protobuf definitions (agent EventStream protocol, plugin contract) + OpenAPI specs, with generated Go/TS clients (plan §6 #5).

Stack: Buf, protoc (connect/gRPC), oapi-codegen; generated Go + TypeScript clients

Part of the **Inari** multi-tenant Internal Developer Platform (GitHub org `7K-Inari`).
Canonical architecture & development plan: [inari-docs/docs/architecture/inari-platform-plan.md](https://github.com/7K-Inari/inari-docs/blob/main/docs/architecture/inari-platform-plan.md)

## Layout

- `proto/inari/agent/v1/` — agent EventStream protocol (bidirectional gRPC stream, CloudEvents-style envelope)
- `proto/inari/plugin/v1/` — versioned plugin contract (hashicorp go-plugin model)
- `proto/inari/tunnel/v2/` — kubectl tunnel protocol with ordered multi-valued headers; tunnel v1 is removed
- `proto/inari/extensions/v1/` — extension-to-control-plane AgentGateway contract (Connect RPC; see `docs/extension-gateway.md`)
- `proto/inari/planlimits/v1/` — generic plan-limits document with presence-safe numeric limits and feature gates
- `proto/inari/provisioning/v1/` — machine-to-machine provisioning contract (Connect RPC; see `docs/provisioning.md`)
- `openapi/openapi.yaml` — REST surface for console/CLI (OpenAPI 3.0)
- `gen/go/`, `gen/ts/` — generated Go and TypeScript clients, **committed to the repo** (see below)

## Development

Prerequisites: `buf`, Go, Node.js, `oapi-codegen`, `yq` (v4, for `import-openapi`).

- `make generate` — regenerate everything (`buf generate`, oapi-codegen, Orval)
- `make import-openapi` — pull the full REST surface from inari-server's offline export (`make export-openapi`) and merge it with `openapi/meta.fragment.yaml` (health endpoints, info, servers) into `openapi/openapi.yaml`; pass `EXPORTED=/path/to/openapi.yaml` to reuse an existing export, or `INARI_SERVER_REF=<ref>` to pin a ref. Run this whenever the inari-server REST surface changes, then `make generate`.
- `make lint` — `buf lint` + `redocly lint`
- `make breaking` — `buf breaking` against `main`; ADR-0019's one-time ignore is limited to `proto/inari/tunnel/v1`, and W6 removes it on the released reset baseline
- `make build` / `make test` — compile and smoke-test both clients
- `make ci` — the full local gate

AgentGateway uses the normal Connect generators; gRPC stubs remain limited to the plugin contract. Its non-protobuf routing metadata constants are maintained in `gen/go/inari/extensions/v1/metadata.go`, a hand-written companion that code generation does not overwrite.

Note: `npm ci` must run with dev dependencies (`npm ci --include=dev`, or unset `NODE_ENV=production`); Orval and TypeScript are devDependencies.

## Generated code policy

Generated output under `gen/` is **committed**, not built only in CI. Consumers pin
`go get github.com/7K-Inari/inari-api@<tag>` and the npm package directly at a git tag,
so the exact contract surface must be reviewable in PRs and resolvable without codegen in
consumer CI. A CI drift check (`make generate && git diff --exit-code`) guarantees
committed code always matches the sources.

## Versioning policy

- Releases are SemVer git tags `vX.Y.Z`; commit messages follow Conventional Commits.
- **Protobuf: additive changes only within a package version.** New fields, messages, or
  RPCs may be added to `inari.*.v1`. Any breaking change (removing/renumbering a field,
  changing a type, renaming a package or service, changing request/response types) requires
  a **new package version** (`v1` → `v2`) — never edit a released version in place.
  `buf breaking` runs in CI against `main` to enforce this.
- **Extension declarations are mandatory.** Missing requested backend/UI declarations return
  `contract_required`; malformed and unsupported declarations remain distinct. See
  `docs/extension-contracts.md` for sequencing and the intentional HTTP transport/schema boundary.
- **OpenAPI: additive changes only** (new endpoints, new optional fields). Breaking changes
  require a new base path (`/api/v2`) and spec version.
- Go modules at v2+ use the `/v2` import-path suffix per Go module semantics; the release
  workflow verifies tag/module-path consistency.

## Consuming

```sh
go get github.com/7K-Inari/inari-api@v0.1.0
npm install @7k-inari/api-client@0.1.0
```

Tagging `vX.Y.Z` runs the release workflow: it re-verifies the full CI gate and publishes
the npm package (requires the `NPM_TOKEN` secret). The Go module is consumable from the
tag itself.
