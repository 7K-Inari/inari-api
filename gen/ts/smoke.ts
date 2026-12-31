import { create, fromBinary, toBinary } from "@bufbuild/protobuf";
import {
  ConnectRequestSchema,
  EventSchema,
  EventType,
} from "./proto/inari/agent/v1/agent_pb";
import {
  CapabilityAction,
  CapabilityKind,
  CapabilityUpdateSchema,
  ManagementMode,
  PingSchema,
  ResyncResponseSchema,
  StatusUpdateSchema,
} from "./proto/inari/agent/v1/events_pb";
import {
  ApplyBundleSchema,
  CommandAckSchema,
  CommandResult,
  CommitPolicy,
  InvokeActionSchema,
  RegisterArgoCDAppSchema,
  RenderRgdInstanceSchema,
} from "./proto/inari/agent/v1/commands_pb";
import {
  RegisterClusterRequestSchema,
  RegisterClusterResponseSchema,
  RegistrationService,
} from "./proto/inari/agent/v1/registration_pb";
import { EventStreamService } from "./proto/inari/agent/v1/agent_pb";
import {
  StringListSchema,
  TunnelCloseSchema,
  TunnelMessageSchema,
  TunnelOpenSchema,
  TunnelService,
} from "./proto/inari/tunnel/v2/tunnel_pb";
import {
  createScaffoldRun,
  exportAuditEvents,
  getHealth,
  getGetClusterKubeconfigUrl,
  listAuditEvents,
  listIdentityProviders,
} from "./rest/client";
import * as restClient from "./rest/client";
import type {
  ApprovalConfig,
  ApprovalThreshold,
  ApproverGroup,
  AutoApproveRule,
  ConfigOutputBody,
  ListEventsOutputBody,
  IAMPolicy,
  IAMRole,
  IAMRoleBinding,
  IAMResourcePolicy,
  UIContract,
  UpdateConfigInputBody,
} from "./rest/client";

type HasKey<T, K extends PropertyKey> = K extends keyof T ? true : false;
type Assert<T extends true> = T;
type GeneratedContractAssertions = [
  Assert<HasKey<ApprovalConfig, "defaultPolicy">>,
  Assert<HasKey<ApprovalConfig, "approvalTtl">>,
  Assert<HasKey<ApprovalConfig, "thresholds">>,
  Assert<HasKey<ApprovalThreshold, "kind" | "gt" | "policy">>,
  Assert<HasKey<ApproverGroup, "name" | "subjects">>,
  Assert<HasKey<AutoApproveRule, "kind" | "itemIds">>,
  Assert<HasKey<ConfigOutputBody, "config" | "orgId" | "updatedAt">>,
  Assert<HasKey<UpdateConfigInputBody, "config">>,
  Assert<HasKey<IAMPolicy, "orgId" | "name" | "statements">>,
  Assert<HasKey<IAMRole, "orgId" | "name" | "policyRefs">>,
  Assert<HasKey<IAMRoleBinding, "orgId" | "name" | "roleRef" | "subjects">>,
  Assert<HasKey<IAMResourcePolicy, "orgId" | "name" | "statements">>,
  Assert<HasKey<UIContract, "hostApi" | "sdk">>,
  Assert<HasKey<ListEventsOutputBody, "events" | "nextCursor">>,
];

const approvalOptionality: ApprovalConfig = { defaultPolicy: "manual", approvalTtl: "24h" };
const configOutput: ConfigOutputBody = {
  config: approvalOptionality,
  orgId: "org:1",
  updatedAt: null,
};
const configInput: UpdateConfigInputBody = { config: approvalOptionality };
const iamPolicy: IAMPolicy = { orgId: "org:1", name: "custom", statements: [] };
const iamRole: IAMRole = { orgId: "org:1", name: "custom", policyRefs: ["custom"] };
const iamBinding: IAMRoleBinding = { orgId: "org:1", name: "custom", roleRef: "custom", subjects: [] };
const iamResourcePolicy: IAMResourcePolicy = { orgId: "org:1", name: "publication", statements: [] };
const auditOutput: ListEventsOutputBody = { events: [] };
const uiContract: UIContract = { hostApi: "inari.ui.v1", sdk: ">=0.1.8 <2.0.0" };
void [configOutput, configInput, iamPolicy, iamRole, iamBinding, iamResourcePolicy, auditOutput, uiContract];

const event = create(EventSchema, {
  eventId: "evt-1",
  resourceId: "res-1",
  type: "inari.agent.heartbeat.v1",
  sequence: 7n,
});
const bytes = toBinary(EventSchema, event);
const decoded = fromBinary(EventSchema, bytes);
if (decoded.eventId !== "evt-1") throw new Error("round trip failed");
if (decoded.sequence !== 7n) throw new Error("sequence round trip failed");

const req = create(ConnectRequestSchema, { event });
if (req.event?.type !== event.type) throw new Error("wrapper failed");

const cap = create(CapabilityUpdateSchema, {
  fullSync: true,
  stateChecksum: "sha256:abc",
  capabilities: [
    {
      kind: CapabilityKind.CRD,
      name: "widgets.example.com",
      managementMode: ManagementMode.OBSERVE_ONLY,
      action: CapabilityAction.UPSERT,
    },
  ],
});
if (cap.capabilities[0]?.kind !== CapabilityKind.CRD) throw new Error("capability failed");

const status = create(StatusUpdateSchema, { message: "ok" });
if (status.message !== "ok") throw new Error("status failed");

const ping = create(PingSchema, { sequence: 1n });
if (ping.sequence !== 1n) throw new Error("ping failed");

const resync = create(ResyncResponseSchema, { appliedThroughSequence: 42n });
if (resync.appliedThroughSequence !== 42n) throw new Error("resync failed");

const bundle = create(ApplyBundleSchema, {
  commandId: "cmd-1",
  source: { case: "ociRef", value: "oci://registry/bundle:v1" },
  policy: CommitPolicy.PULL_REQUEST,
});
if (bundle.source.case !== "ociRef") throw new Error("apply-bundle failed");

const app = create(RegisterArgoCDAppSchema, { commandId: "cmd-2", name: "web" });
const action = create(InvokeActionSchema, { commandId: "cmd-3", action: "restart" });
const rgd = create(RenderRgdInstanceSchema, { commandId: "cmd-4", rgdRef: "oci://registry/rgd:v1" });
const ack = create(CommandAckSchema, { commandId: "cmd-1", result: CommandResult.APPLIED });
void [app, action, rgd, ack];

const regReq = create(RegisterClusterRequestSchema, { registrationToken: "tok-1" });
const regResp = create(RegisterClusterResponseSchema, { clientId: "cluster-1" });
if (regReq.registrationToken !== "tok-1" || regResp.clientId !== "cluster-1") {
  throw new Error("registration failed");
}

if (EventType.CAPABILITY_UPDATE !== 1) throw new Error("enum failed");

const tunnelOpen = create(TunnelMessageSchema, {
  connectionId: "conn-1",
  payload: {
    case: "open",
    value: create(TunnelOpenSchema, {
      method: "GET",
      path: "/api/v1/pods",
      headers: {
        "Impersonate-Group": create(StringListSchema, {
          values: ["/tenant-acme/devs", "/tenant-acme/ops"],
        }),
      },
    }),
  },
});
const tunnelBytes = toBinary(TunnelMessageSchema, tunnelOpen);
const tunnelDecoded = fromBinary(TunnelMessageSchema, tunnelBytes);
if (tunnelDecoded.payload.case !== "open" || tunnelDecoded.payload.value.method !== "GET") {
  throw new Error("tunnel open round trip failed");
}
const impersonationGroups = tunnelDecoded.payload.value.headers["Impersonate-Group"]?.values;
if (
  !impersonationGroups ||
  impersonationGroups.length !== 2 ||
  impersonationGroups[0] !== "/tenant-acme/devs" ||
  impersonationGroups[1] !== "/tenant-acme/ops"
) {
  throw new Error("tunnel repeated headers round trip failed");
}

const tunnelClose = create(TunnelMessageSchema, {
  connectionId: "conn-1",
  payload: { case: "close", value: create(TunnelCloseSchema, { reason: "done" }) },
});
if (tunnelClose.payload.case !== "close") throw new Error("tunnel close payload failed");

void TunnelService;
void getGetClusterKubeconfigUrl;
void [createScaffoldRun, exportAuditEvents, listAuditEvents, listIdentityProviders];

// @ts-expect-error duplicate audit compatibility operation was removed
void restClient.listAuditLog;
// @ts-expect-error duplicate audit export compatibility operation was removed
void restClient.exportAuditLog;
// @ts-expect-error singular identity-provider compatibility operation was removed
void restClient.getIdentityProviderCompat;
// @ts-expect-error legacy scaffold compatibility operation was removed
void restClient.createScaffold;

void RegistrationService;
void EventStreamService;
void getHealth;
console.log("smoke ok");
