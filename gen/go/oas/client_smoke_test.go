package oas

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

func TestClientGetHealth(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(HealthStatus{Status: Ok})
	}))
	t.Cleanup(srv.Close)

	c, err := NewClient(srv.URL)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	resp, err := c.GetHealth(context.Background())
	if err != nil {
		t.Fatalf("GetHealth: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
}

type fullSurfaceOps interface {
	ListTenants(http.ResponseWriter, *http.Request)
	ListClusters(http.ResponseWriter, *http.Request, string, ListClustersParams)
	ListCatalog(http.ResponseWriter, *http.Request, string, ListCatalogParams)
	ListInstances(http.ResponseWriter, *http.Request, string, ListInstancesParams)
	DeployCatalogItem(http.ResponseWriter, *http.Request, string)
	ListCapabilities(http.ResponseWriter, *http.Request, string, string)
	GetSourceCatalogItem(http.ResponseWriter, *http.Request, string, string, string, GetSourceCatalogItemParams)
	ListCatalogSources(http.ResponseWriter, *http.Request)
	GetSourceTemplate(http.ResponseWriter, *http.Request, string, string, string)
	ListResourceTargets(http.ResponseWriter, *http.Request, string, ListResourceTargetsParams)
}

var _ fullSurfaceOps = (ServerInterface)(nil)

func TestServerInterfaceCoversFullSurface(t *testing.T) {}

func qaClient(t *testing.T, h http.HandlerFunc) *ClientWithResponses {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := NewClientWithResponses(srv.URL)
	if err != nil {
		t.Fatalf("NewClientWithResponses: %v", err)
	}
	return c
}

func TestClientGetMetaContractsRoundTrip(t *testing.T) {
	c := qaClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/meta/contracts" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "" {
			t.Fatalf("meta endpoint unexpectedly required authorization: %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		plugins := []string{"inari.plugin.v1"}
		uis := []string{"inari.ui.v1"}
		_ = json.NewEncoder(w).Encode(ContractMetadata{
			PluginContracts: &plugins,
			UiHostApis:      &uis,
			ServerVersion:   "4.1.0-test",
		})
	})
	resp, err := c.GetMetaContractsWithResponse(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil || resp.JSON200.ServerVersion != "4.1.0-test" {
		t.Fatalf("bad meta response: %d %+v", resp.StatusCode(), resp.JSON200)
	}
	if resp.JSON200.PluginContracts == nil || len(*resp.JSON200.PluginContracts) != 1 || (*resp.JSON200.PluginContracts)[0] != "inari.plugin.v1" ||
		resp.JSON200.UiHostApis == nil || len(*resp.JSON200.UiHostApis) != 1 || (*resp.JSON200.UiHostApis)[0] != "inari.ui.v1" {
		t.Fatalf("bad contract sets: %+v", resp.JSON200)
	}
	if resp.Headers200 == nil || resp.Headers200.CacheControl == nil || *resp.Headers200.CacheControl != "no-store" {
		t.Fatalf("missing no-store header: %+v", resp.Headers200)
	}
}

func TestClientListResourceTargetsRoundTrip(t *testing.T) {
	c := qaClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/tenants/acme/resource-targets" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"targets":[]}`))
	})
	resp, err := c.ListResourceTargetsWithResponse(context.Background(), "acme", &ListResourceTargetsParams{})
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil || resp.JSON200.Targets == nil || len(*resp.JSON200.Targets) != 0 {
		t.Fatalf("bad target response: %d %+v", resp.StatusCode(), resp.JSON200)
	}
}

func TestClientListClustersRoundTrip(t *testing.T) {
	c := qaClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/tenants/acme/clusters" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("limit"); got != "25" {
			t.Fatalf("limit query = %q, want 25", got)
		}
		if got := r.URL.Query().Get("cursor"); got != "next" {
			t.Fatalf("cursor query = %q, want next", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"clusters":[{"id":"c1","name":"prod","orgId":"acme","state":"connected","createdAt":"2026-01-01T00:00:00Z","labels":null,"distribution":null}]}`))
	})
	limit, cursor := int64(25), "next"
	resp, err := c.ListClustersWithResponse(context.Background(), "acme", &ListClustersParams{Limit: &limit, Cursor: &cursor})
	if err != nil {
		t.Fatalf("ListClusters: %v", err)
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil || resp.JSON200.Clusters == nil || len(*resp.JSON200.Clusters) != 1 {
		t.Fatalf("bad response: %d %+v", resp.StatusCode(), resp.JSON200)
	}
	if got := (*resp.JSON200.Clusters)[0].Name; got != "prod" {
		t.Fatalf("cluster name = %q", got)
	}
}

func TestClientGetSourceCatalogItem(t *testing.T) {
	c := qaClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/tenants/acme/catalog/core/postgres-aws" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"item":{"id":"core/postgres-aws","name":"postgres-aws","displayName":"PostgreSQL","description":"managed","source":"curated","sourceId":"core","trustTier":"reviewed","approvalPolicy":"auto","createdAt":"2026-01-01T00:00:00Z","versions":[]}}`))
	})
	resp, err := c.GetSourceCatalogItemWithResponse(context.Background(), "acme", "core", "postgres-aws", nil)
	if err != nil {
		t.Fatalf("GetSourceCatalogItem: %v", err)
	}
	if resp.JSON200 == nil || resp.JSON200.Item.Id != "core/postgres-aws" {
		t.Fatalf("bad source-qualified response: %+v", resp.JSON200)
	}
}

func TestClientPathParamsEscaped(t *testing.T) {
	var gotPath string
	c := qaClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"clusters":[]}`))
	})
	if _, err := c.ListClustersWithResponse(context.Background(), "a/b", &ListClustersParams{}); err != nil {
		t.Fatalf("ListClusters: %v", err)
	}
	if gotPath != "/api/v1/tenants/a%2Fb/clusters" {
		t.Fatalf("escaped path = %s", gotPath)
	}
}

func TestClientErrorModelParsed(t *testing.T) {
	c := qaClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]string{"title": "not found", "detail": "no such cluster"})
	})
	resp, err := c.GetClusterWithResponse(context.Background(), "acme", "nope")
	if err != nil {
		t.Fatalf("GetCluster: %v", err)
	}
	if resp.StatusCode() != http.StatusNotFound || resp.ApplicationproblemJSONDefault == nil {
		t.Fatalf("status = %d, error model = %+v", resp.StatusCode(), resp.ApplicationproblemJSONDefault)
	}
}

func TestClientMalformedJSON(t *testing.T) {
	c := qaClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{not json`))
	})
	if _, err := c.ListClustersWithResponse(context.Background(), "acme", &ListClustersParams{}); err == nil {
		t.Fatal("expected error on malformed JSON, got nil")
	}
}

// TestGetClusterKubeconfigRequestPathAndParams verifies the generated request
// builder uses the correct path and serializes the new query parameters.
func TestGetClusterKubeconfigRequestPathAndParams(t *testing.T) {
	mode := GetClusterKubeconfigParamsModeGateway
	grant := DeviceCode
	server := "https://k8s.example.com"
	req, err := NewGetClusterKubeconfigRequest(
		"https://api.inari.example",
		"acme",
		"cluster-1",
		&GetClusterKubeconfigParams{
			Mode:      &mode,
			GrantType: &grant,
			Server:    &server,
		},
	)
	if err != nil {
		t.Fatalf("NewGetClusterKubeconfigRequest: %v", err)
	}
	if req.URL.Path != "/api/v1/tenants/acme/clusters/cluster-1/kubeconfig" {
		t.Fatalf("unexpected path: %s", req.URL.Path)
	}
	q := req.URL.Query()
	if q.Get("mode") != "gateway" {
		t.Fatalf("mode param mismatch: %q", q.Get("mode"))
	}
	if q.Get("grantType") != "device-code" {
		t.Fatalf("grantType param mismatch: %q", q.Get("grantType"))
	}
	if q.Get("server") != "https://k8s.example.com" {
		t.Fatalf("server param mismatch: %q", q.Get("server"))
	}
}

// TestGetClusterKubeconfigRequestNoParams verifies that nil parameters omit
// the query string entirely, letting the server apply its defaults.
func TestGetClusterKubeconfigRequestNoParams(t *testing.T) {
	req, err := NewGetClusterKubeconfigRequest(
		"https://api.inari.example",
		"acme",
		"cluster-1",
		nil,
	)
	if err != nil {
		t.Fatalf("NewGetClusterKubeconfigRequest: %v", err)
	}
	if req.URL.RawQuery != "" {
		t.Fatalf("expected empty query string, got %q", req.URL.RawQuery)
	}
}

// TestClusterAccessInfoNewFieldsRoundTrip verifies that ClusterAccessInfo
// access and tunnel fields marshal/unmarshal through the generated model.
func TestClusterAccessInfoNewFieldsRoundTrip(t *testing.T) {
	info := ClusterAccessInfo{
		IssuerUrl:               "https://keycloak.example/realms/inari",
		KubectlClientId:         "cluster-cluster-1",
		Audience:                "inari-server",
		Organization:            "acme",
		KubectlAccessEnabled:    true,
		ProxyUrl:                strPtr("https://kubeproxy.example"),
		TunnelAvailable:         true,
		TunnelUnavailableReason: strPtr("agent not upgraded"),
	}
	data, err := json.Marshal(info)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got ClusterAccessInfo
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !got.KubectlAccessEnabled {
		t.Fatalf("kubectlAccessEnabled mismatch: got %v", got.KubectlAccessEnabled)
	}
	if got.ProxyUrl == nil || *got.ProxyUrl != "https://kubeproxy.example" {
		t.Fatalf("proxyUrl mismatch: got %v", got.ProxyUrl)
	}
	if !got.TunnelAvailable {
		t.Fatalf("tunnelAvailable mismatch: got %v", got.TunnelAvailable)
	}
	if got.TunnelUnavailableReason == nil || *got.TunnelUnavailableReason != "agent not upgraded" {
		t.Fatalf("tunnelUnavailableReason mismatch: got %v", got.TunnelUnavailableReason)
	}
}

func generatedOpenAPI(t *testing.T) *openapi3.T {
	t.Helper()
	spec, err := GetSpec()
	if err != nil {
		t.Fatalf("GetSpec: %v", err)
	}
	return spec
}

func requireOpenAPISchema(t *testing.T, spec *openapi3.T, name string, properties, required []string) *openapi3.Schema {
	t.Helper()
	ref := spec.Components.Schemas[name]
	if ref == nil || ref.Value == nil {
		t.Fatalf("schema %s is missing", name)
	}
	schema := ref.Value
	for _, property := range properties {
		if schema.Properties[property] == nil {
			t.Errorf("schema %s lacks property %s", name, property)
		}
	}
	requiredSet := make(map[string]bool, len(schema.Required))
	for _, property := range schema.Required {
		requiredSet[property] = true
	}
	for _, property := range required {
		if !requiredSet[property] {
			t.Errorf("schema %s does not require %s", name, property)
		}
	}
	if required != nil {
		for _, property := range schema.Required {
			if !slices.Contains(required, property) {
				t.Errorf("schema %s unexpectedly requires %s", name, property)
			}
		}
	}
	return schema
}

func rejectOpenAPIProperties(t *testing.T, schema *openapi3.Schema, name string, properties ...string) {
	t.Helper()
	for _, property := range properties {
		if schema.Properties[property] != nil {
			t.Errorf("%s contains legacy/UI-only property %s", name, property)
		}
	}
}

func TestGeneratedOpenAPICanonicalRoutes(t *testing.T) {
	spec := generatedOpenAPI(t)
	for _, path := range []string{
		"/api/v1/tenants/{org}/templates/{name}/runs",
		"/api/v1/tenants/{org}/scaffold-runs/{runId}",
		"/api/v1/tenants/{org}/scaffold-runs/{runId}/cancel",
		"/api/v1/tenants/{org}/scaffold-runs/{runId}/retry",
		"/api/v1/tenants/{org}/identity/providers",
		"/api/v1/tenants/{org}/identity/providers/{alias}",
		"/api/v1/tenants/{org}/audit-events",
		"/api/v1/tenants/{org}/audit-events/export",
		"/api/v1/tenants/{org}/extensions",
		"/api/v1/tenants/{org}/extensions/ui",
	} {
		if spec.Paths.Value(path) == nil {
			t.Errorf("canonical path is missing: %s", path)
		}
	}
	for _, path := range []string{
		"/api/v1/tenants/{org}/scaffolds",
		"/api/v1/tenants/{org}/scaffolds/{runId}",
		"/api/v1/tenants/{org}/identity/provider",
		"/api/v1/tenants/{org}/identity/provider/domains",
		"/api/v1/tenants/{org}/identity/provider/secret:rotate",
		"/api/v1/tenants/{org}/audit",
		"/api/v1/tenants/{org}/audit/export",
	} {
		if spec.Paths.Value(path) != nil {
			t.Errorf("legacy path is still exported: %s", path)
		}
	}
	for _, name := range []string{"CreateScaffoldInputBody", "ScaffoldView", "UiAuditEvent", "ListAuditLogOutputBody"} {
		if spec.Components.Schemas[name] != nil {
			t.Errorf("legacy component is still exported: %s", name)
		}
	}
}

func TestGeneratedOpenAPISemanticSchemas(t *testing.T) {
	spec := generatedOpenAPI(t)
	for _, tc := range []struct {
		name       string
		properties []string
		required   []string
	}{
		{name: "ConfigOutputBody", properties: []string{"config", "orgId", "updatedAt"}, required: []string{"config", "orgId", "updatedAt"}},
		{name: "UpdateConfigInputBody", properties: []string{"config"}, required: []string{"config"}},
		{name: "ApprovalConfig", properties: []string{"defaultPolicy", "approvalTtl", "thresholds", "approverGroups", "autoApprove"}, required: []string{"defaultPolicy", "approvalTtl"}},
		{name: "ApprovalThreshold", properties: []string{"kind", "gt", "policy"}, required: []string{"kind", "gt", "policy"}},
		{name: "ApproverGroup", properties: []string{"name", "subjects"}, required: []string{"name", "subjects"}},
		{name: "AutoApproveRule", properties: []string{"kind", "itemIds"}, required: []string{"kind", "itemIds"}},
		{name: "IAMPolicy", properties: []string{"orgId", "name", "statements"}, required: []string{"orgId", "name", "statements"}},
		{name: "IAMRole", properties: []string{"orgId", "name", "policyRefs"}, required: []string{"orgId", "name", "policyRefs"}},
		{name: "IAMRoleBinding", properties: []string{"orgId", "name", "roleRef", "subjects"}, required: []string{"orgId", "name", "roleRef", "subjects"}},
		{name: "IAMResourcePolicy", properties: []string{"orgId", "name", "statements"}, required: []string{"orgId", "name", "statements"}},
		// The request schema deliberately rejects missing sdk/hostApi with generic
		// 422 before ContractPolicy; see docs/extension-contracts.md.
		{name: "UIContract", properties: []string{"hostApi", "sdk"}, required: []string{"hostApi", "sdk"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requireOpenAPISchema(t, spec, tc.name, tc.properties, tc.required)
		})
	}

	approval := requireOpenAPISchema(t, spec, "ApprovalConfig", nil, nil)
	rejectOpenAPIProperties(t, approval, "ApprovalConfig", "action", "approvalsRequired", "autoApproveRules", "orgId", "updatedBy", "updatedAt")
	for _, property := range []string{"thresholds", "approverGroups", "autoApprove"} {
		if slices.Contains(approval.Required, property) {
			t.Errorf("ApprovalConfig property %s must remain optional", property)
		}
	}
	for property, want := range map[string]string{
		"thresholds":     "#/components/schemas/ApprovalThreshold",
		"approverGroups": "#/components/schemas/ApproverGroup",
		"autoApprove":    "#/components/schemas/AutoApproveRule",
	} {
		ref := approval.Properties[property]
		if ref == nil || ref.Value == nil || ref.Value.Items == nil || ref.Value.Items.Ref != want {
			t.Errorf("ApprovalConfig %s items = %+v, want %s", property, ref, want)
		}
	}
	threshold := requireOpenAPISchema(t, spec, "ApprovalThreshold", nil, nil)
	rejectOpenAPIProperties(t, threshold, "ApprovalThreshold", "action", "approvalsRequired")
	autoApprove := requireOpenAPISchema(t, spec, "AutoApproveRule", nil, nil)
	rejectOpenAPIProperties(t, autoApprove, "AutoApproveRule", "action", "condition")

	output := requireOpenAPISchema(t, spec, "ConfigOutputBody", nil, nil)
	rejectOpenAPIProperties(t, output, "ConfigOutputBody", "updatedBy", "rules")
	if config := output.Properties["config"]; config == nil || config.Ref != "#/components/schemas/ApprovalConfig" {
		t.Errorf("approval GET config = %+v, want ApprovalConfig", config)
	}
	if updatedAt := output.Properties["updatedAt"]; updatedAt == nil || updatedAt.Value == nil || !updatedAt.Value.Nullable {
		t.Errorf("approval updatedAt must remain nullable: %+v", updatedAt)
	}
	input := requireOpenAPISchema(t, spec, "UpdateConfigInputBody", nil, nil)
	rejectOpenAPIProperties(t, input, "UpdateConfigInputBody", "defaultPolicy", "approvalTtl", "thresholds", "approverGroups", "autoApprove", "autoApproveRules", "orgId", "updatedBy", "updatedAt")
	if config := input.Properties["config"]; config == nil || config.Ref != "#/components/schemas/ApprovalConfig" {
		t.Errorf("approval PUT config = %+v, want nested ApprovalConfig", config)
	}

	policy := requireOpenAPISchema(t, spec, "IAMPolicy", nil, nil)
	if statements := policy.Properties["statements"]; statements == nil || statements.Value == nil || statements.Value.Items == nil || statements.Value.Items.Ref != "#/components/schemas/IAMStatement" {
		t.Errorf("IAM policy statements = %+v, want IAMStatement array", statements)
	}
	for _, legacy := range []string{"ListOrgVisibilityOutputBody", "OrgVisibilityEntry"} {
		if spec.Components.Schemas[legacy] != nil {
			t.Errorf("legacy visibility schema %s is still exported", legacy)
		}
	}
}

func TestGeneratedOpenAPIAuditContract(t *testing.T) {
	spec := generatedOpenAPI(t)
	list := spec.Paths.Value("/api/v1/tenants/{org}/audit-events")
	export := spec.Paths.Value("/api/v1/tenants/{org}/audit-events/export")
	if list == nil || list.Get == nil || export == nil || export.Get == nil {
		t.Fatal("canonical audit list/export operations are missing")
	}
	parameters := make(map[string]bool)
	for _, ref := range list.Get.Parameters {
		if ref.Value != nil {
			parameters[ref.Value.Name] = true
		}
	}
	for _, name := range []string{"action", "actor", "objectType", "from", "to", "limit", "cursor"} {
		if !parameters[name] {
			t.Errorf("audit list lacks parameter %s", name)
		}
	}
	exportParameters := make(map[string]bool)
	for _, ref := range export.Get.Parameters {
		if ref.Value != nil {
			exportParameters[ref.Value.Name] = true
		}
	}
	for _, name := range []string{"action", "actor", "objectType", "from", "to", "limit"} {
		if !exportParameters[name] {
			t.Errorf("audit export lacks parameter %s", name)
		}
	}
	if exportParameters["cursor"] {
		t.Error("audit export must not accept cursor")
	}
	response := list.Get.Responses.Value("200")
	if response == nil || response.Value == nil || response.Value.Content == nil {
		t.Fatal("audit list lacks 200 response")
	}
	content := response.Value.Content.Get("application/json")
	if content == nil || content.Schema == nil || content.Schema.Ref != "#/components/schemas/ListEventsOutputBody" {
		t.Fatalf("audit list response schema = %+v", content)
	}
	body := requireOpenAPISchema(t, spec, "ListEventsOutputBody", []string{"events", "nextCursor"}, []string{"events"})
	events := body.Properties["events"]
	if events == nil || events.Value == nil || events.Value.Items == nil || events.Value.Items.Ref != "#/components/schemas/AuditEvent" {
		t.Fatalf("audit events do not reference AuditEvent: %+v", events)
	}
	for _, required := range body.Required {
		if required == "nextCursor" {
			t.Error("nextCursor must remain optional")
		}
	}
	requireOpenAPISchema(t, spec, "AuditEvent", []string{"id", "orgId", "actor", "action", "objectType", "objectId", "createdAt"}, []string{"id", "orgId", "actor", "action", "objectType", "objectId", "createdAt"})
}

func strPtr(s string) *string { return &s }
