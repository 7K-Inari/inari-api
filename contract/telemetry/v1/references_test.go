package telemetry_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	telemetry "github.com/7K-Inari/inari-api/contract/telemetry/v1"
)

func TestOfflineReferencesAndQueries(t *testing.T) {
	catalog := canonicalMetricCatalog(t)
	if len(catalog.Consumers) != 18 {
		t.Fatalf("consumer register has %d entries, want 18", len(catalog.Consumers))
	}
	queries := 0
	planned := 0
	for _, metric := range catalog.Metrics {
		for _, ref := range metric.TestRefs {
			if ref.Status == telemetry.ReferencePlanned {
				planned++
			}
		}
	}
	if planned == 0 {
		t.Fatal("no planned producer test expectations are registered")
	}
	for _, consumer := range catalog.Consumers {
		if consumer.Query == "" {
			continue
		}
		queries++
		for _, old := range []string{"inari_db_pool_acquire_count", "inari_db_pool_acquire_duration_seconds", "inari_kubeproxy_connections_total", "inari_kubeproxy_tunnel_sessions"} {
			if strings.Contains(consumer.Query, old) {
				t.Errorf("%s uses legacy name %s", consumer.ID, old)
			}
		}
	}
	if queries != 7 {
		t.Fatalf("registered query expressions = %d, want six chart alerts plus event recovery", queries)
	}
}

func workspaceRoot(t *testing.T) string {
	t.Helper()
	root := os.Getenv("INARI_WORKSPACE_ROOT")
	if root == "" || filepath.IsAbs(root) {
		return root
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repositoryRoot := wd
	for {
		if _, err := os.Stat(filepath.Join(repositoryRoot, "go.mod")); err == nil {
			return filepath.Clean(filepath.Join(repositoryRoot, root))
		}
		parent := filepath.Dir(repositoryRoot)
		if parent == repositoryRoot {
			t.Fatalf("cannot locate inari-api repository root from %s", wd)
		}
		repositoryRoot = parent
	}
}

func TestReferencePathsAreSafeAndResolvable(t *testing.T) {
	catalog := canonicalMetricCatalog(t)
	root := workspaceRoot(t)
	if root == "" {
		t.Log("offline reference validation passed; physical sibling checks were not requested")
		return
	}
	seen := map[string]bool{}
	for _, metric := range catalog.Metrics {
		refs := append(append([]telemetry.Reference{}, metric.TestRefs...), metric.EvidenceRefs...)
		for _, producer := range metric.Producers {
			refs = append(refs, producer.TestRefs...)
			refs = append(refs, producer.EvidenceRefs...)
		}
		for _, ref := range refs {
			if ref.Status != telemetry.ReferenceExisting || seen[ref.Repository+"|"+ref.Path] {
				continue
			}
			seen[ref.Repository+"|"+ref.Path] = true
			if _, err := os.Stat(filepath.Join(root, ref.Repository, filepath.FromSlash(ref.Path))); err != nil {
				t.Errorf("existing reference %s: %v", ref.ID, err)
			}
		}
	}
	for _, slo := range canonicalSLOCatalog(t).SLOs {
		for _, ref := range slo.EvidenceRefs {
			if ref.Status != telemetry.ReferenceExisting || seen[ref.Repository+"|"+ref.Path] {
				continue
			}
			seen[ref.Repository+"|"+ref.Path] = true
			if _, err := os.Stat(filepath.Join(root, ref.Repository, filepath.FromSlash(ref.Path))); err != nil {
				t.Errorf("existing SLO reference %s: %v", ref.ID, err)
			}
		}
	}
}

func TestWorkspaceConsumersMatchCatalog(t *testing.T) {
	catalog := canonicalMetricCatalog(t)
	root := workspaceRoot(t)
	if root == "" {
		t.Log("offline consumer validation passed; physical workspace checks were not requested")
		return
	}
	literalNames := map[string]bool{
		"consumer-runtime-db-counter-expectations": true,
		"consumer-cache-scrape-expectations":       true,
	}
	for _, consumer := range catalog.Consumers {
		raw, err := os.ReadFile(filepath.Join(root, consumer.Repository, filepath.FromSlash(consumer.Path)))
		if err != nil {
			t.Errorf("consumer %s: %v", consumer.ID, err)
			continue
		}
		content := string(raw)
		checkNames := consumer.Kind == "prometheus_rule" || consumer.Kind == "go_query" || consumer.Kind == "markdown" || consumer.Kind == "historical_decision" || literalNames[consumer.ID]
		if !checkNames {
			continue
		}
		for _, name := range consumer.CurrentNames {
			needle := name
			if strings.Contains(needle, "*") {
				needle = strings.Split(needle, "*")[0]
			}
			if !strings.Contains(content, needle) {
				t.Errorf("consumer %s does not contain current name/prefix %s", consumer.ID, needle)
			}
		}
	}
	raw, err := os.ReadFile(filepath.Join(root, "inari-docs", "docs", "ops", "metrics-assessment.md"))
	if err != nil {
		t.Fatalf("metrics assessment: %v", err)
	}
	document := string(raw)
	normalizedDocument := strings.ReplaceAll(document, `\|`, `|`)
	for _, consumer := range catalog.Consumers {
		if !strings.Contains(document, consumer.ID) {
			t.Errorf("assessment is missing consumer %s", consumer.ID)
		}
		if consumer.Query != "" && !strings.Contains(normalizedDocument, consumer.Query) {
			t.Errorf("assessment consumer %s query diverges from the catalog", consumer.ID)
		}
	}
	for _, metric := range catalog.Metrics {
		if !strings.Contains(document, metric.ID) {
			t.Errorf("assessment implementation/evidence index is missing metric ID %s", metric.ID)
		}
		if !strings.Contains(document, metric.OTelName) || !strings.Contains(document, metric.PrometheusName) {
			t.Errorf("assessment implementation/evidence index is missing names for %s", metric.ID)
		}
	}
	for i := 1; i <= 51; i++ {
		id := fmt.Sprintf("BASE-%03d", i)
		if !strings.Contains(document, id) {
			t.Errorf("assessment current-state baseline is missing %s", id)
		}
	}
	slos := canonicalSLOCatalog(t)
	for _, slo := range slos.SLOs {
		if !strings.Contains(document, slo.ID) {
			t.Errorf("assessment is missing SLO %s", slo.ID)
		}
	}
	for _, query := range slos.Queries {
		if !strings.Contains(document, query.ID) {
			t.Errorf("assessment is missing query %s", query.ID)
		}
		if !strings.Contains(normalizedDocument, query.Expression) {
			t.Errorf("assessment query %s expression diverges from the catalog", query.ID)
		}
	}
}
