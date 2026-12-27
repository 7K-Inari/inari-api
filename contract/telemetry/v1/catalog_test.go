package telemetry_test

import (
	"os"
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
