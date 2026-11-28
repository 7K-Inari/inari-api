# Generic audit-event ingestion

`POST /api/v1/tenants/{org}/audit-events` appends an external event to the
Inari audit log. The operation is implemented by inari-server and included in
the normal OpenAPI export; it is not a provisioning-service RPC.

## Identity

Callers use a short-lived OIDC client-credentials bearer token accepted by
inari-server. The token must carry the `audit` scope and an exact configured
OAuth client/subject pair. User tokens, organization claims, and tenant
membership do not authorize machine ingestion. The same dedicated identity can
be allowed to read the resulting events through the existing audit-list API.

## Generic event envelope

The request contains:

- `eventId`: the caller's stable external event identity;
- `actor`: the actor attribution supplied by the trusted service;
- `action`, `objectType`, and `objectId`: generic audit routing fields;
- `payload`: a bounded JSON object owned by the caller.

The public contract does not assign semantics to payload fields such as actor
metadata, origin, reasons, or before/after values. Those are policies of the
private caller.

## Replay and timestamps

The server binds the event ID to the authenticated client and a canonical
request hash. Repeating the same event returns the original audit UUID;
reusing it with different content conflicts. The server assigns the durable
`createdAt` timestamp and records the authenticated machine as the
impersonator. Clients must retry an uncertain append with the same event ID and
body rather than manufacturing a new event.
