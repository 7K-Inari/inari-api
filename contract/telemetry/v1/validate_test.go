package telemetry_test

import (
	"strings"
	"testing"

	telemetry "github.com/7K-Inari/inari-api/contract/telemetry/v1"
	"go.yaml.in/yaml/v3"
)

func cloneMetricCatalog(t *testing.T, in *telemetry.MetricCatalog) *telemetry.MetricCatalog {
	t.Helper()
	raw, err := yaml.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out telemetry.MetricCatalog
	if err := yaml.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return &out
}

func TestMetricCatalogValidation(t *testing.T) {
	if err := validMetricCatalog(t).Validate(); err != nil {
		t.Fatalf("valid catalog rejected: %v", err)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*telemetry.MetricCatalog)
		want   string
	}{
		{name: "missing version", mutate: func(c *telemetry.MetricCatalog) { c.Version = "" }, want: "version"},
		{name: "duplicate id", mutate: func(c *telemetry.MetricCatalog) {
			m := c.Metrics[0]
			m.OTelName = "inari.other"
			m.PrometheusName = "inari_other_total"
			m.SemanticType = telemetry.SemanticCounter
			m.Unit = telemetry.UnitDimensionless
			m.BucketSet = ""
			m.Producers[0].EstimatedActiveSeries = 2
			c.Metrics = append(c.Metrics, m)
		}, want: "duplicate id"},
		{name: "duplicate otel name", mutate: func(c *telemetry.MetricCatalog) {
			m := c.Metrics[0]
			m.ID = "server.other"
			m.PrometheusName = "http_server_other_seconds"
			c.Metrics = append(c.Metrics, m)
		}, want: "duplicate otelName"},
		{name: "duplicate prometheus name", mutate: func(c *telemetry.MetricCatalog) {
			m := c.Metrics[0]
			m.ID = "server.other"
			m.OTelName = "http.server.other.duration"
			c.Metrics = append(c.Metrics, m)
		}, want: "duplicate prometheusName"},
		{name: "semantic type", mutate: func(c *telemetry.MetricCatalog) { c.Metrics[0].SemanticType = "summary" }, want: "semanticType"},
		{name: "histogram bucket required", mutate: func(c *telemetry.MetricCatalog) { c.Metrics[0].BucketSet = "" }, want: "bucketSet"},
		{name: "non histogram buckets", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].SemanticType = telemetry.SemanticGauge
		}, want: "must not reference"},
		{name: "unknown bucket set", mutate: func(c *telemetry.MetricCatalog) { c.Metrics[0].BucketSet = "missing" }, want: "unknown bucketSet"},
		{name: "bucket unit", mutate: func(c *telemetry.MetricCatalog) { c.BucketSets[0].Unit = telemetry.UnitBytes }, want: "unit"},
		{name: "bucket ordering", mutate: func(c *telemetry.MetricCatalog) { c.BucketSets[0].Boundaries[1] = 0.001 }, want: "strictly increasing"},
		{name: "empty attributes", mutate: func(c *telemetry.MetricCatalog) { c.Metrics[0].Attributes[0].Values = nil }, want: "finite"},
		{name: "duplicate attribute values", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].Attributes[0].Values = []string{"success", "success"}
		}, want: "duplicate"},
		{name: "forbidden identity", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].Attributes[0].Name = "tenant_id"
		}, want: "forbidden"},
		{name: "raw url value", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].Attributes[0].Values = []string{"https://example.test"}
		}, want: "URL"},
		{name: "raw path value", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].Attributes[0].Values = []string{"/api/v1/tenants/acme"}
		}, want: "path"},
		{name: "payload", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].Attributes[0].Name = "payload"
		}, want: "forbidden"},
		{name: "token", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].Attributes[0].Name = "token"
		}, want: "forbidden"},
		{name: "kubernetes name", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].Attributes[0].Name = "k8s.pod.name"
		}, want: "forbidden"},
		{name: "concrete route identity", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].Attributes[0].Name = "http.route"
			c.Metrics[0].Attributes[0].Values = []string{"/api/v1/tenants/acme/clusters/cluster-1"}
		}, want: "route"},
		{name: "resource attribute", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].ResourceAttributes[0].Name = "k8s.pod.name"
		}, want: "resourceAttributes"},
		{name: "owner", mutate: func(c *telemetry.MetricCatalog) { c.Metrics[0].Producers[0].Owner = "" }, want: "owner"},
		{name: "test expectation", mutate: func(c *telemetry.MetricCatalog) { c.Metrics[0].TestRefs = nil }, want: "testRefs"},
		{name: "producer test expectation", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].Producers[0].TestRefs = nil
		}, want: "testRefs"},
		{name: "exposure", mutate: func(c *telemetry.MetricCatalog) { c.Metrics[0].Producers[0].Exposure.Protocols = nil }, want: "protocols"},
		{name: "runtime download", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].Producers[0].Exposure.RuntimeCatalogDownload = true
		}, want: "runtimeCatalogDownload"},
		{name: "tenant central export", mutate: func(c *telemetry.MetricCatalog) {
			p := &c.Metrics[0].Producers[0]
			p.Service = telemetry.ProducerAgent
			p.Exposure.CentralExportAllowed = true
		}, want: "centralExportAllowed"},
		{name: "series arithmetic", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].Producers[0].EstimatedActiveSeries = 1
		}, want: "estimatedActiveSeries"},
		{name: "label bound", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].Producers[0].LabelCardinality = 3
			c.Metrics[0].Producers[0].EstimatedActiveSeries = 42
		}, want: "labelCardinality"},
		{name: "budget", mutate: func(c *telemetry.MetricCatalog) { c.SeriesBudgets[0].ReservedSeries = 5000 }, want: "budget"},
		{name: "reference traversal", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].TestRefs[0].Path = "../secret"
		}, want: "path"},
		{name: "unknown consumer metric", mutate: func(c *telemetry.MetricCatalog) {
			c.Consumers = []telemetry.ConsumerReference{{
				ID: "consumer-test", Repository: "inari-server", Path: "internal/metrics/runtime_test.go", Kind: "go_test",
				CurrentNames: []string{"inari_old"}, RequiredMetricIDs: []string{"missing"}, Action: "update_expectations", OwningWave: "W2",
			}}
		}, want: "unknown metric"},
		{name: "unknown query metric", mutate: func(c *telemetry.MetricCatalog) {
			c.Consumers = []telemetry.ConsumerReference{{
				ID: "consumer-query", Repository: "inari-server", Path: "test/load/query.go", Kind: "go_query",
				CurrentNames: []string{"inari_old_total"}, RequiredMetricIDs: []string{"server.http.request.duration"},
				Action: "replace_query", OwningWave: "W2", Query: "sum(inari_missing_total)",
			}}
		}, want: "unknown metric"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			catalog := cloneMetricCatalog(t, validMetricCatalog(t))
			tc.mutate(catalog)
			err := catalog.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
}
