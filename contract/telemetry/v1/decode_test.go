package telemetry_test

import (
	"strings"
	"testing"

	telemetry "github.com/7K-Inari/inari-api/contract/telemetry/v1"
	"go.yaml.in/yaml/v3"
)

const validMetricYAML = `apiVersion: inari.dev/telemetry/v1
kind: MetricCatalog
version: v1
bucketSets:
  - id: api_http_seconds_v1
    unit: s
    boundaries: [0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10]
seriesBudgets:
  - producer: server
    limit: 5000
    reservedSeries: 0
    formula: sum(estimatedActiveSeries) + reservedSeries <= limit
  - producer: kubeproxy
    limit: 5000
    reservedSeries: 0
    formula: sum(estimatedActiveSeries) + reservedSeries <= limit
  - producer: agent
    limit: 2000
    reservedSeries: 0
    formula: sum(estimatedActiveSeries) + reservedSeries <= limit
metrics:
  - id: server.http.request.duration
    description: Bounded HTTP request duration.
    otelName: http.server.request.duration
    prometheusName: http_server_request_duration_seconds
    semanticType: histogram
    unit: s
    bucketSet: api_http_seconds_v1
    attributes:
      - name: result
        required: true
        values: [success, error]
    resourceAttributes:
      - {name: service.name, source: constant, cardinality: 1, values: [inari-server]}
      - {name: service.version, source: build, cardinality: 1}
      - {name: service.instance.id, source: deployment_instance, cardinality: 1}
      - {name: deployment.environment.name, source: deployment_config, cardinality: 1, values: [ci, e2e, development, staging, production]}
    aggregation: {crossPod: sum, rate: sum, currentState: not_applicable, quantile: histogram_buckets}
    lifecycle: stable
    implementationStatus: planned
    privacyClass: operational_nonidentifying
    producers:
      - service: server
        owner: inari-server-maintainers
        package: internal/metrics
        implementationStatus: planned
        observation: Server-observed HTTP request duration.
        exposure:
          protocols: [prometheus, otlp]
          visibility: central_private
          listener: ':9090'
          path: /metrics
          disabledByDefault: false
          centralExportAllowed: true
          runtimeCatalogDownload: false
          publicExposureAllowed: false
        labelCardinality: 2
        estimatedActiveSeries: 28
        testRefs:
          - {id: test-server-http, repository: inari-server, path: internal/metrics/http_test.go, status: planned, symbol: TestHTTPMetrics}
        evidenceRefs:
          - {id: evidence-load, repository: inari-docs, path: docs/ops/load-test-v1.md, status: existing}
    testRefs:
      - {id: test-server-http, repository: inari-server, path: internal/metrics/http_test.go, status: planned, symbol: TestHTTPMetrics}
    evidenceRefs:
      - {id: evidence-load, repository: inari-docs, path: docs/ops/load-test-v1.md, status: existing}
    queryRefs: []
consumers: []
`

func validMetricCatalog(t *testing.T) *telemetry.MetricCatalog {
	t.Helper()
	var catalog telemetry.MetricCatalog
	if err := yaml.Unmarshal([]byte(validMetricYAML), &catalog); err != nil {
		t.Fatal(err)
	}
	return &catalog
}

func validSLOCatalog() *telemetry.SLOCatalog {
	ratio := 0.999
	return &telemetry.SLOCatalog{
		APIVersion: telemetry.APIVersion,
		Kind:       telemetry.SLOCatalogKind,
		Version:    "v1",
		SLOs: []telemetry.SLODefinition{{
			ID: "rest-api-availability", Journey: "REST API", Scope: "REST user requests",
			Exclusions: []string{"health", "metrics", "static"},
			Components: []telemetry.SLIComponent{{
				ID: "requests", GoodEvents: "result=success", TotalEvents: "result in success,error",
				MetricIDs: []string{"server.http.request.duration"}, QueryRefs: []string{"query-api-availability"},
			}},
			MetricIDs: []string{"server.http.request.duration"}, Evaluation: telemetry.EvaluationRealRequestRatio,
			Target: telemetry.SLOTarget{Window: "30d", AvailabilityRatio: &ratio}, Status: "existing_target_new_sli", RollingSLOApproved: true,
			SampleGates: telemetry.SampleGates{
				ShortWindows:  []telemetry.SampleWindow{{Window: "5m", MinimumValidEvents: 30}, {Window: "1h", MinimumValidEvents: 30}, {Window: "2h", MinimumValidEvents: 30}, {Window: "1d", MinimumValidEvents: 30}},
				RollingWindow: telemetry.SampleWindow{Window: "30d", MinimumValidEvents: 1000}, BelowMinimum: "insufficient_data", CollectionAbsent: "unknown",
			},
			Synthetic:    telemetry.SyntheticRecommendation{Recommended: true, Independent: true, IntervalSeconds: 60, Journeys: []string{"api-read"}, RatioSharing: "forbidden", Deployed: false},
			EvidenceRefs: []telemetry.Reference{{ID: "evidence-ha", Repository: "inari-docs", Path: "docs/operator-guide/high-availability.md", Status: telemetry.ReferenceExisting}},
			QueryRefs:    []string{"query-api-availability"},
		}},
		Queries: []telemetry.QueryExample{{
			ID: "query-api-availability", Source: telemetry.EvaluationRealRequestRatio, ProducerService: telemetry.ProducerServer,
			MetricIDs:  []string{"server.http.request.duration"},
			Expression: `sum(rate(http_server_request_duration_seconds_count{service_name="inari-server",result="success"}[5m])) / sum(rate(http_server_request_duration_seconds_count{service_name="inari-server",result=~"success|error"}[5m]))`,
		}},
	}
}

func TestDecodeMetricCatalog(t *testing.T) {
	catalog, err := telemetry.DecodeMetricCatalog([]byte(validMetricYAML))
	if err != nil {
		t.Fatalf("DecodeMetricCatalog: %v", err)
	}
	if len(catalog.Metrics) != 1 || catalog.Metrics[0].ID != "server.http.request.duration" {
		t.Fatalf("unexpected catalog: %+v", catalog)
	}
}

func TestDecodeSLOCatalogRejectsMalformedDocuments(t *testing.T) {
	raw, err := yaml.Marshal(validSLOCatalog())
	if err != nil {
		t.Fatal(err)
	}
	valid := string(raw)
	for _, tc := range []struct{ name, input, want string }{
		{name: "empty", input: "", want: "empty"},
		{name: "non mapping", input: "- item\n", want: "mapping"},
		{name: "unknown", input: valid + "unknown: true\n", want: "unknown"},
		{name: "duplicate", input: strings.Replace(valid, "version: v1", "version: v1\nversion: v2", 1), want: "duplicate"},
		{name: "multiple documents", input: valid + "---\n{}\n", want: "multiple"},
		{name: "non finite target", input: strings.Replace(valid, "0.999", ".nan", 1), want: "finite"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := telemetry.DecodeSLOCatalog([]byte(tc.input))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestDecodeRejectsEmptyUnknownDuplicateAndMultiDocument(t *testing.T) {
	for _, tc := range []struct{ name, input, want string }{
		{name: "empty", input: "", want: "empty"},
		{name: "non mapping", input: "- item\n", want: "mapping"},
		{name: "unknown", input: validMetricYAML + "unknown: true\n", want: "unknown"},
		{name: "malformed", input: "apiVersion: [\n", want: "invalid YAML"},
		{name: "root duplicate", input: strings.Replace(validMetricYAML, "version: v1", "version: v1\nversion: v2", 1), want: "duplicate"},
		{name: "nested duplicate", input: strings.Replace(validMetricYAML, "    unit: s\n", "    unit: s\n    unit: By\n", 1), want: "duplicate"},
		{name: "non finite bucket", input: strings.Replace(validMetricYAML, "0.01", ".nan", 1), want: "finite"},
		{name: "multiple documents", input: validMetricYAML + "---\n{}\n", want: "multiple"},
		{name: "invalid header", input: strings.Replace(validMetricYAML, telemetry.APIVersion, "inari.dev/v2", 1), want: "apiVersion"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := telemetry.DecodeMetricCatalog([]byte(tc.input))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
}
