package telemetry_test

import (
	"os"
	"strings"
	"testing"

	telemetry "github.com/7K-Inari/inari-api/contract/telemetry/v1"
)

var expectedInitialOTelNames = []string{
	"http.server.request.duration", "http.server.active_requests",
	"inari.cache.operations", "inari.cache.invalidations", "inari.fga.check", "inari.fga.check.duration",
	"inari.outbox.delivery.outcomes", "inari.outbox.delivery.duration", "inari.outbox.delivery.backlog",
	"inari.outbox.delivery.oldest_age", "inari.outbox.delivery.dead_letters", "inari.outbox.delivery.retries",
	"inari.outbox.listener.events", "inari.outbox.replay.events", "inari.outbox.retention.events",
	"inari.outbox.delivery.last_success_timestamp",
	"inari.agent.registration.duration", "inari.agent.registration.events",
	"inari.agent.stream.establish.duration", "inari.agent.stream.establish.events", "inari.agent.session.events",
	"inari.agent.sessions.active", "inari.agent.sessions.local", "inari.agent.session.renewal.operations",
	"inari.agent.session.renewal.sessions", "inari.agent.session.renewal.duration", "inari.agent.listener.events",
	"inari.agent.command.events", "inari.agent.command.duration", "inari.agent.command.roundtrip.duration",
	"inari.agent.command.delivered_batch.size", "inari.agent.sync.duration", "inari.agent.session.ownership.convergence.duration",
	"inari.capability.operations", "inari.capability.items", "inari.capability.store_statements",
	"inari.capability.operation.duration", "inari.status.reports",
	"inari.authz.rebuild.operations", "inari.authz.rebuild.duration", "inari.authz.rebuild.last_success_timestamp",
	"inari.authz.reconciliation.operations", "inari.authz.reconciliation.duration", "inari.authz.reconciliation.last_success_timestamp",
	"inari.db.pool.max_connections", "inari.db.pool.total_connections", "inari.db.pool.acquired_connections",
	"inari.db.pool.idle_connections", "inari.db.pool.constructing_connections", "inari.db.pool.acquires",
	"inari.db.pool.acquire_duration", "inari.db.pool.empty_acquires", "inari.db.pool.canceled_acquires",
	"inari.agent.stream.sessions", "inari.agent.stream.session.duration", "inari.agent.stream.send_queue_depth",
	"inari.agent.stream.events_queue_depth", "inari.agent.stream.connected", "inari.agent.stream.reconnect.duration",
	"inari.agent.stream.reconnect.events", "inari.agent.stream.queue.capacity", "inari.agent.stream.queue.blocked.duration",
	"inari.agent.token.refresh.duration", "inari.agent.token.refresh.events", "inari.agent.sync.last_success_timestamp",
	"inari.agent.status.reports", "inari.agent.capability.updates_sent", "inari.agent.capability.update_batch_size",
	"inari.agent.capability.update_chunk",
	"inari.kubeproxy.request.duration", "inari.kubeproxy.connection.events", "inari.kubeproxy.connections.active",
	"inari.kubeproxy.connection.open.duration", "inari.kubeproxy.relayed.bytes", "inari.kubeproxy.tunnel.sessions.active",
	"inari.kubeproxy.tunnel.session.events", "inari.kubeproxy.tunnel.heartbeat.failures",
	"inari.tunnel.sessions.active", "inari.tunnel.connections.active", "inari.tunnel.connection.open.duration",
	"inari.tunnel.connection.duration", "inari.tunnel.relayed.bytes", "inari.tunnel.connection.events",
	"inari.extension.invocation.duration", "inari.extension.invocations",
}

func canonicalMetricCatalog(t *testing.T) *telemetry.MetricCatalog {
	t.Helper()
	raw, err := os.ReadFile("catalog/metrics.yaml")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := telemetry.DecodeMetricCatalog(raw)
	if err != nil {
		t.Fatalf("DecodeMetricCatalog: %v", err)
	}
	return catalog
}

func metricByOTelName(catalog *telemetry.MetricCatalog, name string) *telemetry.MetricDefinition {
	for i := range catalog.Metrics {
		if catalog.Metrics[i].OTelName == name {
			return &catalog.Metrics[i]
		}
	}
	return nil
}

func TestInitialMetricCoverage(t *testing.T) {
	catalog := canonicalMetricCatalog(t)
	if len(expectedInitialOTelNames) != 85 {
		t.Fatalf("test inventory has %d names, want 85", len(expectedInitialOTelNames))
	}
	if len(catalog.Metrics) != len(expectedInitialOTelNames) {
		t.Fatalf("catalog has %d metrics, want %d", len(catalog.Metrics), len(expectedInitialOTelNames))
	}
	producerCounts := map[telemetry.ProducerService]int{}
	for _, name := range expectedInitialOTelNames {
		metric := metricByOTelName(catalog, name)
		if metric == nil {
			t.Errorf("missing metric %s", name)
			continue
		}
		for _, producer := range metric.Producers {
			producerCounts[producer.Service]++
		}
	}
	for service, want := range map[telemetry.ProducerService]int{
		telemetry.ProducerServer: 53, telemetry.ProducerAgent: 23, telemetry.ProducerKubeproxy: 8,
		telemetry.ProducerTunnelAgent: 6, telemetry.ProducerExtensionSDK: 2, telemetry.ProducerReferenceExtension: 2,
	} {
		if producerCounts[service] != want {
			t.Errorf("producer %s has %d definitions, want %d", service, producerCounts[service], want)
		}
	}
	for _, name := range []string{
		"inari.agent.registration.duration", "inari.agent.registration.events",
		"inari.agent.stream.establish.duration", "inari.agent.stream.establish.events",
		"inari.agent.command.duration", "inari.agent.command.events", "inari.agent.sync.duration",
	} {
		metric := metricByOTelName(catalog, name)
		if metric == nil || len(metric.Producers) != 2 || metric.Producers[0].Service != telemetry.ProducerServer || metric.Producers[1].Service != telemetry.ProducerAgent {
			t.Errorf("shared metric %s must have server then agent producers: %+v", name, metric)
		}
	}
}

func TestHTTPMethodFallbackContract(t *testing.T) {
	catalog := canonicalMetricCatalog(t)
	want := map[string]bool{
		"http.server.request.duration":     true,
		"http.server.active_requests":      true,
		"inari.kubeproxy.request.duration": true,
	}
	seen := 0
	for _, metric := range catalog.Metrics {
		for _, attr := range metric.Attributes {
			if attr.Name != "http.request.method" {
				continue
			}
			hasFallback := false
			for _, value := range attr.Values {
				if value == "_OTHER" {
					hasFallback = true
				}
			}
			if want[metric.OTelName] && !hasFallback {
				t.Errorf("%s http.request.method values = %v, want bounded _OTHER fallback", metric.OTelName, attr.Values)
			}
			if hasFallback {
				seen++
				if !want[metric.OTelName] {
					t.Errorf("%s unexpectedly permits _OTHER", metric.OTelName)
				}
			}
		}
	}
	if seen != len(want) {
		t.Fatalf("_OTHER method allowlists = %d, want %d", seen, len(want))
	}
}

func TestCanonicalMetricCatalogMatchesJSONSchema(t *testing.T) {
	if err := validateDocument(t, compileSchema(t, "metric-catalog-v1.schema.json"), canonicalMetricCatalog(t)); err != nil {
		t.Fatalf("canonical metric catalog rejected by schema: %v", err)
	}
}

func TestApprovedMetricCorrections(t *testing.T) {
	catalog := canonicalMetricCatalog(t)
	for _, tc := range []struct{ name, prometheus string }{
		{"inari.db.pool.acquires", "inari_db_pool_acquires_total"},
		{"inari.db.pool.acquire_duration", "inari_db_pool_acquire_duration_seconds_total"},
		{"inari.db.pool.empty_acquires", "inari_db_pool_empty_acquires_total"},
		{"inari.db.pool.canceled_acquires", "inari_db_pool_canceled_acquires_total"},
	} {
		metric := metricByOTelName(catalog, tc.name)
		if metric == nil || metric.SemanticType != telemetry.SemanticCounter || metric.PrometheusName != tc.prometheus {
			t.Errorf("DB correction %s = %+v, want counter %s", tc.name, metric, tc.prometheus)
		}
	}
	global := metricByOTelName(catalog, "inari.agent.sessions.active")
	if global == nil || global.SemanticType != telemetry.SemanticGauge || global.Aggregation.CrossPod != "max" {
		t.Fatalf("global sessions = %+v, want DB-backed gauge with max", global)
	}
	local := metricByOTelName(catalog, "inari.agent.sessions.local")
	if local == nil || local.Aggregation.CrossPod != "diagnostic_only" {
		t.Fatalf("local sessions = %+v, want diagnostic_only", local)
	}
	for _, name := range []string{"inari.kubeproxy.connections.active", "inari.kubeproxy.tunnel.sessions.active"} {
		if metric := metricByOTelName(catalog, name); metric == nil || metric.SemanticType != telemetry.SemanticGauge {
			t.Errorf("active kubeproxy metric %s = %+v, want gauge", name, metric)
		}
	}
}

func TestExposureContracts(t *testing.T) {
	catalog := canonicalMetricCatalog(t)
	for _, metric := range catalog.Metrics {
		for _, producer := range metric.Producers {
			exposure := producer.Exposure
			if exposure.RuntimeCatalogDownload || exposure.PublicExposureAllowed {
				t.Errorf("%s/%s permits runtime download or public exposure", metric.ID, producer.Service)
			}
			if (producer.Service == telemetry.ProducerAgent || producer.Service == telemetry.ProducerTunnelAgent) && exposure.CentralExportAllowed {
				t.Errorf("%s/%s permits central tenant export", metric.ID, producer.Service)
			}
		}
	}
}

func canonicalSLOCatalog(t *testing.T) *telemetry.SLOCatalog {
	t.Helper()
	raw, err := os.ReadFile("catalog/slos.yaml")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := telemetry.DecodeSLOCatalog(raw)
	if err != nil {
		t.Fatalf("DecodeSLOCatalog: %v", err)
	}
	return catalog
}

func sloByID(catalog *telemetry.SLOCatalog, id string) *telemetry.SLODefinition {
	for i := range catalog.SLOs {
		if catalog.SLOs[i].ID == id {
			return &catalog.SLOs[i]
		}
	}
	return nil
}

func TestCanonicalSLOCatalog(t *testing.T) {
	metrics := canonicalMetricCatalog(t)
	slos := canonicalSLOCatalog(t)
	if err := telemetry.ValidateCatalogs(metrics, slos); err != nil {
		t.Fatalf("ValidateCatalogs: %v", err)
	}
	if err := validateDocument(t, compileSchema(t, "slo-catalog-v1.schema.json"), slos); err != nil {
		t.Fatalf("canonical SLO catalog rejected by schema: %v", err)
	}
	want := []string{"rest-api-availability", "agent-control-availability", "api-read-latency-load-gate", "token-path-load-gate", "agent-reconnect-cold-start-gate", "command-ack-load-gate", "capability-status-sync-gate", "event-delivery-gate", "authorization-convergence-gate", "backup-recovery-gate", "kubectl-relay-measurement"}
	if len(slos.SLOs) != len(want) {
		t.Fatalf("SLO count = %d, want %d", len(slos.SLOs), len(want))
	}
	for _, id := range want {
		if sloByID(slos, id) == nil {
			t.Errorf("missing SLO %s", id)
		}
	}
}

func TestSLOAvailabilityScopesAreSeparate(t *testing.T) {
	catalog := canonicalSLOCatalog(t)
	api := sloByID(catalog, "rest-api-availability")
	agent := sloByID(catalog, "agent-control-availability")
	if api == nil || agent == nil || api.Target.AvailabilityRatio == nil || agent.Target.AvailabilityRatio == nil {
		t.Fatal("API and agent-control availability targets are required")
	}
	if *api.Target.AvailabilityRatio != 0.999 || *agent.Target.AvailabilityRatio != 0.999 || api.Target.Window != "30d" || agent.Target.Window != "30d" {
		t.Fatalf("availability targets diverged: API %+v agent %+v", api.Target, agent.Target)
	}
	if len(agent.Components) != 4 {
		t.Fatalf("agent-control components = %d, want registration/stream/command/ingestion", len(agent.Components))
	}
	for _, component := range agent.Components {
		if len(component.MetricIDs) != 1 {
			t.Errorf("component %s pools independent agent operations: %+v", component.ID, component.MetricIDs)
		}
	}
}

func TestSLOSampleGatesAndMissingData(t *testing.T) {
	catalog := canonicalSLOCatalog(t)
	for _, slo := range catalog.SLOs {
		if slo.SampleGates.CollectionAbsent != "unknown" || slo.Synthetic.Deployed || !slo.Synthetic.Independent || slo.Synthetic.RatioSharing != "forbidden" {
			t.Errorf("%s has invalid missing-data or synthetic semantics", slo.ID)
		}
		if slo.Evaluation == telemetry.EvaluationRealRequestRatio || slo.Evaluation == telemetry.EvaluationHistogramQuantile {
			if slo.SampleGates.BelowMinimum != "insufficient_data" || slo.SampleGates.RollingWindow.MinimumValidEvents != 1000 {
				t.Errorf("%s lost real-request sample gates", slo.ID)
			}
			for _, window := range slo.SampleGates.ShortWindows {
				if window.MinimumValidEvents != 30 {
					t.Errorf("%s short window %s has %d events", slo.ID, window.Window, window.MinimumValidEvents)
				}
			}
		}
	}
}

func TestHistogramQueriesAggregateBuckets(t *testing.T) {
	catalog := canonicalSLOCatalog(t)
	for _, query := range catalog.Queries {
		if strings.Contains(strings.ToLower(query.Expression), "avg(") || strings.Contains(strings.ToLower(query.Expression), "synthetic") {
			t.Errorf("%s averages percentiles or mixes synthetics: %s", query.ID, query.Expression)
		}
		if strings.Contains(query.Expression, "histogram_quantile(1.0") {
			t.Errorf("%s derives an exact maximum from a histogram quantile: %s", query.ID, query.Expression)
		}
		if query.Source == telemetry.EvaluationHistogramQuantile && (!strings.Contains(query.Expression, "_bucket") || !strings.Contains(query.Expression, "histogram_quantile") || !strings.Contains(query.Expression, "by (le")) {
			t.Errorf("%s does not aggregate histogram buckets: %s", query.ID, query.Expression)
		}
	}
}

func TestSLOQueriesPreserveScopeAndThresholdSemantics(t *testing.T) {
	catalog := canonicalSLOCatalog(t)
	wantParts := map[string][]string{
		"query-api-availability":           {`http_route!~"/healthz|/readyz|/metrics"`},
		"query-api-read-p95":               {`http_route=~"/api/v1/.*"`},
		"query-api-read-p99":               {`http_route=~"/api/v1/.*"`},
		"query-agent-command-availability": {`stage="total"`, "by (operation)"},
		"query-command-ack-p95":            {`stage="total"`, "by (le, operation)"},
		"query-command-ack-p99":            {`stage="total"`, "by (le, operation)"},
		"query-event-delivery-p95":         {"by (le, handler)"},
		"query-outbox-oldest-max":          {"by (handler)"},
		"query-outbox-drain-max":           {"by (handler)"},
	}
	thresholds := map[string]string{
		"query-agent-reconnect-max":        "30",
		"query-agent-stream-establish-max": "120",
		"query-fleet-resync-max":           "300",
		"query-capability-sync-max":        "120",
	}
	for _, query := range catalog.Queries {
		for _, part := range wantParts[query.ID] {
			if !strings.Contains(query.Expression, part) {
				t.Errorf("%s lost scoped selector %q: %s", query.ID, part, query.Expression)
			}
		}
		if threshold, ok := thresholds[query.ID]; ok {
			if query.Source != telemetry.EvaluationMeasurementOnly || !strings.Contains(query.Expression, `le="`+threshold+`"`) || !strings.Contains(query.Expression, "_count") || !strings.Contains(query.Expression, "== 1") {
				t.Errorf("%s does not prove the exact %s second bucket threshold: %+v", query.ID, threshold, query)
			}
		}
	}
}
