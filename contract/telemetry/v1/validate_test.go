package telemetry_test

import (
	"math"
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
		{name: "counter suffix", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].SemanticType = telemetry.SemanticCounter
			c.Metrics[0].Unit = telemetry.UnitDimensionless
			c.Metrics[0].PrometheusName = "http_server_requests"
			c.Metrics[0].BucketSet = ""
		}, want: "_total"},
		{name: "seconds suffix", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].SemanticType = telemetry.SemanticGauge
			c.Metrics[0].Unit = telemetry.UnitSeconds
			c.Metrics[0].PrometheusName = "http_server_active"
			c.Metrics[0].BucketSet = ""
		}, want: "_seconds"},
		{name: "byte counter suffix", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].SemanticType = telemetry.SemanticCounter
			c.Metrics[0].Unit = telemetry.UnitBytes
			c.Metrics[0].PrometheusName = "http_server_requests_bytes"
			c.Metrics[0].BucketSet = ""
		}, want: "_bytes_total"},
		{name: "histogram bucket required", mutate: func(c *telemetry.MetricCatalog) { c.Metrics[0].BucketSet = "" }, want: "bucketSet"},
		{name: "non histogram buckets", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].SemanticType = telemetry.SemanticGauge
		}, want: "must not reference"},
		{name: "unknown bucket set", mutate: func(c *telemetry.MetricCatalog) { c.Metrics[0].BucketSet = "missing" }, want: "unknown bucketSet"},
		{name: "bucket unit", mutate: func(c *telemetry.MetricCatalog) { c.BucketSets[0].Unit = telemetry.UnitBytes }, want: "unit"},
		{name: "bucket ordering", mutate: func(c *telemetry.MetricCatalog) { c.BucketSets[0].Boundaries[1] = 0.001 }, want: "strictly increasing"},
		{name: "zero bucket", mutate: func(c *telemetry.MetricCatalog) { c.BucketSets[0].Boundaries[0] = 0 }, want: "strictly increasing"},
		{name: "negative bucket", mutate: func(c *telemetry.MetricCatalog) { c.BucketSets[0].Boundaries[0] = -1 }, want: "strictly increasing"},
		{name: "nan bucket", mutate: func(c *telemetry.MetricCatalog) { c.BucketSets[0].Boundaries[1] = math.NaN() }, want: "finite"},
		{name: "infinite bucket", mutate: func(c *telemetry.MetricCatalog) { c.BucketSets[0].Boundaries[1] = math.Inf(1) }, want: "finite"},
		{name: "empty attributes", mutate: func(c *telemetry.MetricCatalog) { c.Metrics[0].Attributes[0].Values = nil }, want: "finite"},
		{name: "duplicate attribute values", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].Attributes[0].Values = []string{"success", "success"}
		}, want: "duplicate"},
		{name: "forbidden identity", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].Attributes[0].Name = "tenant_id"
		}, want: "forbidden"},
		{name: "forbidden bare identity", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].Attributes[0].Name = "tenant"
		}, want: "forbidden"},
		{name: "forbidden identity name", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].Attributes[0].Name = "cluster_name"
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
		{name: "payload excerpt", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].Attributes[0].Values = []string{`{"username":"alice"}`}
		}, want: "payload"},
		{name: "token", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].Attributes[0].Name = "token"
		}, want: "forbidden"},
		{name: "kubernetes name", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].Attributes[0].Name = "k8s.pod.name"
		}, want: "forbidden"},
		{name: "kubernetes deployment name", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].Attributes[0].Name = "k8s.deployment.name"
		}, want: "forbidden"},
		{name: "raw HTTP path attribute", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].Attributes[0].Name = "http.path"
		}, want: "forbidden"},
		{name: "concrete route identity", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].Attributes[0].Name = "http.route"
			c.Metrics[0].Attributes[0].Values = []string{"/api/v1/tenants/acme/clusters/cluster-1"}
		}, want: "route"},
		{name: "raw route query", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].Attributes[0].Name = "http.route"
			c.Metrics[0].Attributes[0].Values = []string{"/api/v1/tenants/{org}?token=abc"}
		}, want: "query"},
		{name: "resource attribute", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].ResourceAttributes[0].Name = "k8s.pod.name"
		}, want: "resourceAttributes"},
		{name: "producer service identity", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].ResourceAttributes[0].Values = []string{"inari-agent"}
		}, want: "service.name"},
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
		{name: "budget overflow", mutate: func(c *telemetry.MetricCatalog) {
			c.SeriesBudgets[0].ReservedSeries = int(^uint(0) >> 1)
		}, want: "budget"},
		{name: "reference traversal", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].TestRefs[0].Path = "../secret"
		}, want: "path"},
		{name: "repository traversal", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].TestRefs[0].Repository = ".."
			c.Metrics[0].Producers[0].TestRefs[0].Repository = ".."
		}, want: "repository"},
		{name: "reference repository root", mutate: func(c *telemetry.MetricCatalog) {
			c.Metrics[0].TestRefs[0].Path = "."
			c.Metrics[0].Producers[0].TestRefs[0].Path = "."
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

func TestSeriesBudgetBoundary(t *testing.T) {
	catalog := validMetricCatalog(t)
	catalog.SeriesBudgets[0].ReservedSeries = 5000 - catalog.Metrics[0].Producers[0].EstimatedActiveSeries
	if err := catalog.Validate(); err != nil {
		t.Fatalf("exact series budget rejected: %v", err)
	}
	catalog.SeriesBudgets[0].ReservedSeries++
	if err := catalog.Validate(); err == nil || !strings.Contains(err.Error(), "budget") {
		t.Fatalf("error = %v, want over-budget rejection", err)
	}
}

func TestForbiddenAttributeAliases(t *testing.T) {
	for _, name := range []string{
		"org_id", "team_id", "user_id", "subject_id", "agent_id", "command_id", "request_id", "resource_id",
		"raw_url", "query_string", "authorization", "error.message", "repository_name", "remote_entry_url", "k8s.namespace.name",
	} {
		t.Run(name, func(t *testing.T) {
			catalog := validMetricCatalog(t)
			catalog.Metrics[0].Attributes[0].Name = name
			if err := catalog.Validate(); err == nil || !strings.Contains(err.Error(), "forbidden") {
				t.Fatalf("error = %v, want forbidden attribute rejection", err)
			}
		})
	}
}

func cloneSLOCatalog(t *testing.T, in *telemetry.SLOCatalog) *telemetry.SLOCatalog {
	t.Helper()
	raw, err := yaml.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out telemetry.SLOCatalog
	if err := yaml.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return &out
}

func TestSLOCatalogValidation(t *testing.T) {
	if err := validSLOCatalog().Validate(); err != nil {
		t.Fatalf("valid SLO catalog rejected: %v", err)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*telemetry.SLOCatalog)
		want   string
	}{
		{name: "version", mutate: func(c *telemetry.SLOCatalog) { c.Version = "" }, want: "version"},
		{name: "duplicate slo", mutate: func(c *telemetry.SLOCatalog) { c.SLOs = append(c.SLOs, c.SLOs[0]) }, want: "duplicate SLO"},
		{name: "duplicate query", mutate: func(c *telemetry.SLOCatalog) { c.Queries = append(c.Queries, c.Queries[0]) }, want: "duplicate query"},
		{name: "short gate", mutate: func(c *telemetry.SLOCatalog) { c.SLOs[0].SampleGates.ShortWindows[0].MinimumValidEvents = 29 }, want: "30"},
		{name: "missing short window", mutate: func(c *telemetry.SLOCatalog) {
			c.SLOs[0].SampleGates.ShortWindows = c.SLOs[0].SampleGates.ShortWindows[1:]
		}, want: "5m"},
		{name: "rolling gate", mutate: func(c *telemetry.SLOCatalog) { c.SLOs[0].SampleGates.RollingWindow.MinimumValidEvents = 999 }, want: "1000"},
		{name: "insufficient state", mutate: func(c *telemetry.SLOCatalog) { c.SLOs[0].SampleGates.BelowMinimum = "healthy" }, want: "insufficient_data"},
		{name: "unknown state", mutate: func(c *telemetry.SLOCatalog) { c.SLOs[0].SampleGates.CollectionAbsent = "healthy" }, want: "unknown"},
		{name: "synthetic dependence", mutate: func(c *telemetry.SLOCatalog) { c.SLOs[0].Synthetic.Independent = false }, want: "independent"},
		{name: "synthetic sharing", mutate: func(c *telemetry.SLOCatalog) { c.SLOs[0].Synthetic.RatioSharing = "allowed" }, want: "forbidden"},
		{name: "deployed synthetic", mutate: func(c *telemetry.SLOCatalog) { c.SLOs[0].Synthetic.Deployed = true }, want: "deployed"},
		{name: "availability target", mutate: func(c *telemetry.SLOCatalog) { c.SLOs[0].Target.AvailabilityRatio = nil }, want: "availabilityRatio"},
		{name: "nan availability target", mutate: func(c *telemetry.SLOCatalog) {
			value := math.NaN()
			c.SLOs[0].Target.AvailabilityRatio = &value
		}, want: "finite"},
		{name: "infinite latency target", mutate: func(c *telemetry.SLOCatalog) {
			c.SLOs[0].Target.Latency = []telemetry.LatencyObjective{{Percentile: "p95", ThresholdSeconds: math.Inf(1), Scenario: "S1"}}
		}, want: "finite"},
		{name: "components", mutate: func(c *telemetry.SLOCatalog) { c.SLOs[0].Components = nil }, want: "components"},
		{name: "query reference", mutate: func(c *telemetry.SLOCatalog) { c.SLOs[0].QueryRefs = []string{"missing"} }, want: "unknown query"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			catalog := cloneSLOCatalog(t, validSLOCatalog())
			tc.mutate(catalog)
			err := catalog.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestQueryExpressionMustMatchDeclaredMetrics(t *testing.T) {
	metrics := canonicalMetricCatalog(t)
	slos := canonicalSLOCatalog(t)
	slos.Queries[0].Expression = `sum(rate(inari_agent_registration_events_total{service_name="inari-server"}[5m]))`
	err := telemetry.ValidateCatalogs(metrics, slos)
	if err == nil || !strings.Contains(err.Error(), "undeclared metric") {
		t.Fatalf("error = %v, want undeclared metric", err)
	}
}

func TestSharedQueryMustSelectDeclaredProducer(t *testing.T) {
	metrics := canonicalMetricCatalog(t)
	slos := canonicalSLOCatalog(t)
	slos.Queries[1].Expression = strings.ReplaceAll(slos.Queries[1].Expression, `service_name="inari-server"`, `service_name="inari-agent"`)
	err := telemetry.ValidateCatalogs(metrics, slos)
	if err == nil || !strings.Contains(err.Error(), `service_name="inari-server"`) {
		t.Fatalf("error = %v, want exact producer selector", err)
	}
}

func TestSharedQueryRejectsMixedProducers(t *testing.T) {
	metrics := canonicalMetricCatalog(t)
	slos := canonicalSLOCatalog(t)
	slos.Queries[1].Expression += ` or sum(rate(inari_agent_registration_events_total{service_name="inari-agent"}[5m]))`
	err := telemetry.ValidateCatalogs(metrics, slos)
	if err == nil || !strings.Contains(err.Error(), "shared metric") {
		t.Fatalf("error = %v, want mixed-producer rejection", err)
	}
}

func TestCrossCatalogValidation(t *testing.T) {
	if err := telemetry.ValidateCatalogs(validMetricCatalog(t), validSLOCatalog()); err != nil {
		t.Fatalf("valid catalogs rejected: %v", err)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*telemetry.MetricCatalog, *telemetry.SLOCatalog)
		want   string
	}{
		{name: "unknown metric", mutate: func(_ *telemetry.MetricCatalog, c *telemetry.SLOCatalog) { c.SLOs[0].MetricIDs = []string{"missing"} }, want: "unknown metric"},
		{name: "unknown component metric", mutate: func(_ *telemetry.MetricCatalog, c *telemetry.SLOCatalog) {
			c.SLOs[0].Components[0].MetricIDs = []string{"missing"}
		}, want: "unknown metric"},
		{name: "unknown query metric", mutate: func(_ *telemetry.MetricCatalog, c *telemetry.SLOCatalog) {
			c.Queries[0].MetricIDs = []string{"missing"}
		}, want: "unknown metric"},
		{name: "unknown query name", mutate: func(_ *telemetry.MetricCatalog, c *telemetry.SLOCatalog) {
			c.Queries[0].Expression = "sum(inari_missing_total)"
		}, want: "unknown metric"},
		{name: "percentile average", mutate: func(_ *telemetry.MetricCatalog, c *telemetry.SLOCatalog) {
			c.Queries[0].Expression = "avg(http_server_request_duration_seconds)"
		}, want: "average"},
		{name: "grouped percentile average", mutate: func(_ *telemetry.MetricCatalog, c *telemetry.SLOCatalog) {
			c.Queries[0].Source = telemetry.EvaluationHistogramQuantile
			c.Queries[0].Expression = "avg by (operation) (histogram_quantile(0.95, sum(rate(http_server_request_duration_seconds_bucket[5m])) by (le, operation)))"
		}, want: "average"},
		{name: "missing bucket aggregation", mutate: func(_ *telemetry.MetricCatalog, c *telemetry.SLOCatalog) {
			c.Queries[0].Source = telemetry.EvaluationHistogramQuantile
			c.Queries[0].Expression = "histogram_quantile(0.95, sum(rate(http_server_request_duration_seconds_count[5m])))"
		}, want: "_bucket"},
		{name: "synthetic mixed", mutate: func(_ *telemetry.MetricCatalog, c *telemetry.SLOCatalog) {
			c.Queries[0].Expression += " or synthetic_success"
		}, want: "synthetic"},
		{name: "producer mismatch", mutate: func(_ *telemetry.MetricCatalog, c *telemetry.SLOCatalog) {
			c.Queries[0].ProducerService = telemetry.ProducerAgent
		}, want: "producer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			metrics := cloneMetricCatalog(t, validMetricCatalog(t))
			slos := cloneSLOCatalog(t, validSLOCatalog())
			tc.mutate(metrics, slos)
			err := telemetry.ValidateCatalogs(metrics, slos)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
}
