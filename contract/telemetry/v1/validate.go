package telemetry

import (
	"fmt"
	"math"
	"path"
	"reflect"
	"regexp"
	"strings"
)

var (
	idPattern          = regexp.MustCompile(`^[a-z][a-z0-9]*(?:[.-][a-z0-9]+)*$`)
	snakeIDPattern     = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	otelPattern        = regexp.MustCompile(`^[a-z][a-z0-9]*(?:[._][a-z0-9]+)*$`)
	promPattern        = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	wavePattern        = regexp.MustCompile(`^W[1-5]$`)
	queryNameRE        = regexp.MustCompile(`(?:inari|http)_[a-z0-9_]+`)
	averageQueryRE     = regexp.MustCompile(`(?i)\bavg(?:_over_time)?\s*(?:\(|by\s|without\s)`)
	repositoryPattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	serviceSelectorRE  = regexp.MustCompile(`service_name\s*(=~|!~|!=|=)\s*"([^"]*)"`)
	forbiddenAttrExact = map[string]bool{
		"tenant": true, "tenantname": true, "tenantslug": true,
		"org": true, "orgname": true, "orgslug": true, "organization": true, "organizationname": true, "organizationslug": true,
		"team": true, "teamname": true, "teamslug": true,
		"cluster": true, "clustername": true, "agent": true, "agentname": true,
		"user": true, "username": true, "subject": true, "subjectname": true,
		"command": true, "commandname": true, "request": true, "resource": true, "resourcename": true,
		"url": true, "uri": true, "path": true, "rawpath": true, "query": true,
		"repository": true, "repositoryurl": true, "remoteentry": true,
		"k8snamespace": true, "kubernetesnamespace": true,
	}
	forbiddenAttr = []string{
		"tenantid", "tenantuuid", "orgid", "orguuid", "organizationid", "organizationuuid", "teamid", "teamuuid",
		"clusterid", "clusteruuid", "agentid", "agentuuid", "userid", "useruuid", "subjectid", "subjectuuid",
		"commandid", "commanduuid", "requestid", "requestuuid", "resourceid", "resourceuuid", "rawurl", "urlpath",
		"httpurl", "httppath", "httptarget", "httpquery", "requestpath", "requesturi", "requesturl", "rawquery",
		"querystring", "payload", "token", "authorization", "secret", "errormessage",
		"repositoryname", "remoteentryurl", "k8spodname", "k8snamespacename", "kubernetesname", "kubernetesresourcename",
	}
)

func field(path, format string, args ...any) error {
	return fmt.Errorf("telemetry: %s: %s", path, fmt.Sprintf(format, args...))
}

func (c *MetricCatalog) Validate() error {
	if c == nil {
		return field("metricCatalog", "is required")
	}
	if c.APIVersion != APIVersion {
		return field("apiVersion", "must be %q", APIVersion)
	}
	if c.Kind != MetricCatalogKind {
		return field("kind", "must be %q", MetricCatalogKind)
	}
	if c.Version != "v1" {
		return field("version", "must be v1")
	}

	buckets := map[string]BucketSet{}
	for i, set := range c.BucketSets {
		prefix := fmt.Sprintf("bucketSets[%d]", i)
		if !snakeIDPattern.MatchString(set.ID) {
			return field(prefix+".id", "invalid stable ID %q", set.ID)
		}
		if _, exists := buckets[set.ID]; exists {
			return field(prefix+".id", "duplicate bucket set %q", set.ID)
		}
		if !validUnit(set.Unit) {
			return field(prefix+".unit", "unsupported unit %q", set.Unit)
		}
		if len(set.Boundaries) == 0 {
			return field(prefix+".boundaries", "at least one finite boundary is required")
		}
		previous := 0.0
		for _, boundary := range set.Boundaries {
			if math.IsNaN(boundary) || math.IsInf(boundary, 0) || boundary <= previous {
				return field(prefix+".boundaries", "values must be finite, positive, and strictly increasing")
			}
			previous = boundary
		}
		buckets[set.ID] = set
	}

	budgets, err := c.validateBudgets()
	if err != nil {
		return err
	}
	consumerIDs := map[string]bool{}
	for i, consumer := range c.Consumers {
		if consumerIDs[consumer.ID] {
			return field(fmt.Sprintf("consumers[%d].id", i), "duplicate consumer %q", consumer.ID)
		}
		consumerIDs[consumer.ID] = true
		if err := validateConsumer(consumer, i); err != nil {
			return err
		}
	}

	metricIDs := map[string]bool{}
	otelNames := map[string]bool{}
	promNames := map[string]bool{}
	metricByProm := map[string]MetricDefinition{}
	metricByID := map[string]MetricDefinition{}
	for _, metric := range c.Metrics {
		if metricIDs[metric.ID] {
			return field("metrics", "duplicate id %q", metric.ID)
		}
		if otelNames[metric.OTelName] {
			return field("metrics", "duplicate otelName %q", metric.OTelName)
		}
		if promNames[metric.PrometheusName] {
			return field("metrics", "duplicate prometheusName %q", metric.PrometheusName)
		}
		metricIDs[metric.ID] = true
		otelNames[metric.OTelName] = true
		promNames[metric.PrometheusName] = true
		metricByProm[metric.PrometheusName] = metric
		metricByID[metric.ID] = metric
	}
	if len(c.Metrics) == 0 {
		return field("metrics", "at least one metric is required")
	}

	totals := map[ProducerService]int{}
	references := map[string]Reference{}
	for i := range c.Metrics {
		metric := &c.Metrics[i]
		if err := validateMetric(metric, i, buckets, consumerIDs, references); err != nil {
			return err
		}
		for _, producer := range metric.Producers {
			totals[producer.Service] += producer.EstimatedActiveSeries
		}
	}
	for service, budget := range budgets {
		if service == ProducerAgent && exceedsSeriesBudget(totals[ProducerTunnelAgent], budget.ReservedSeries, budget.Limit) {
			return field("seriesBudgets", "tunnel-agent active-series budget exceeded: custom=%d reserved=%d limit=%d", totals[ProducerTunnelAgent], budget.ReservedSeries, budget.Limit)
		}
		if exceedsSeriesBudget(totals[service], budget.ReservedSeries, budget.Limit) {
			return field("seriesBudgets", "%s active-series budget exceeded: custom=%d reserved=%d limit=%d", service, totals[service], budget.ReservedSeries, budget.Limit)
		}
	}
	for i, consumer := range c.Consumers {
		for _, id := range consumer.RequiredMetricIDs {
			if !metricIDs[id] {
				return field(fmt.Sprintf("consumers[%d].requiredMetricIds", i), "unknown metric %q", id)
			}
		}
		if consumer.Query != "" {
			if err := validateQueryExpression(consumer.Query, metricByProm); err != nil {
				return field(fmt.Sprintf("consumers[%d].query", i), "%v", err)
			}
			if err := validateQueryMetricSet(consumer.Query, consumer.RequiredMetricIDs, metricByID, metricByProm); err != nil {
				return field(fmt.Sprintf("consumers[%d].query", i), "%v", err)
			}
		}
	}
	return nil
}

func (c *MetricCatalog) validateBudgets() (map[ProducerService]SeriesBudget, error) {
	want := map[ProducerService]int{ProducerServer: 5000, ProducerKubeproxy: 5000, ProducerAgent: 2000}
	out := map[ProducerService]SeriesBudget{}
	for i, budget := range c.SeriesBudgets {
		limit, ok := want[budget.Producer]
		if !ok {
			return nil, field(fmt.Sprintf("seriesBudgets[%d].producer", i), "unsupported budget producer %q", budget.Producer)
		}
		if _, exists := out[budget.Producer]; exists {
			return nil, field(fmt.Sprintf("seriesBudgets[%d].producer", i), "duplicate budget for %s", budget.Producer)
		}
		if budget.Limit != limit {
			return nil, field(fmt.Sprintf("seriesBudgets[%d].limit", i), "must be %d", limit)
		}
		if budget.ReservedSeries < 0 || strings.TrimSpace(budget.Formula) == "" {
			return nil, field(fmt.Sprintf("seriesBudgets[%d]", i), "reservedSeries and formula are required")
		}
		out[budget.Producer] = budget
	}
	for producer := range want {
		if _, ok := out[producer]; !ok {
			return nil, field("seriesBudgets", "missing %s budget", producer)
		}
	}
	return out, nil
}

func exceedsSeriesBudget(custom, reserved, limit int) bool {
	return custom < 0 || reserved < 0 || reserved > limit || custom > limit-reserved
}

func validateMetric(metric *MetricDefinition, index int, buckets map[string]BucketSet, consumerIDs map[string]bool, references map[string]Reference) error {
	prefix := fmt.Sprintf("metrics[%d]", index)
	if !idPattern.MatchString(metric.ID) {
		return field(prefix+".id", "invalid stable ID %q", metric.ID)
	}
	if strings.TrimSpace(metric.Description) == "" {
		return field(prefix+".description", "is required")
	}
	if !otelPattern.MatchString(metric.OTelName) || strings.HasPrefix(metric.OTelName, "inari.browser.") {
		return field(prefix+".otelName", "invalid or out-of-scope name %q", metric.OTelName)
	}
	if !promPattern.MatchString(metric.PrometheusName) {
		return field(prefix+".prometheusName", "invalid Prometheus name %q", metric.PrometheusName)
	}
	for _, old := range []string{"inari_db_pool_acquire_count", "inari_db_pool_acquire_duration_seconds", "inari_kubeproxy_connections", "inari_kubeproxy_connections_total", "inari_kubeproxy_tunnel_sessions"} {
		if metric.PrometheusName == old {
			return field(prefix+".prometheusName", "legacy name %q cannot be a canonical alias", old)
		}
	}
	if !validUnit(metric.Unit) {
		return field(prefix+".unit", "unsupported unit %q", metric.Unit)
	}
	if err := validateTypeAndName(metric, prefix); err != nil {
		return err
	}
	if metric.SemanticType == SemanticHistogram {
		set, ok := buckets[metric.BucketSet]
		if !ok {
			return field(prefix+".bucketSet", "unknown bucketSet %q", metric.BucketSet)
		}
		if set.Unit != metric.Unit {
			return field(prefix+".unit", "does not match bucket set unit %q", set.Unit)
		}
	} else if metric.BucketSet != "" {
		return field(prefix+".bucketSet", "non-histogram must not reference buckets")
	}
	if metric.Attributes == nil {
		return field(prefix+".attributes", "must be an explicit finite list")
	}
	if err := validateAttributes(metric.Attributes, prefix+".attributes"); err != nil {
		return err
	}
	if err := validateResourceAttributes(metric.ResourceAttributes, prefix); err != nil {
		return err
	}
	if err := validateAggregation(metric, prefix); err != nil {
		return err
	}
	if metric.Lifecycle != LifecycleStable && metric.Lifecycle != LifecycleDeprecated {
		return field(prefix+".lifecycle", "unsupported lifecycle %q", metric.Lifecycle)
	}
	if !validImplementationStatus(metric.ImplementationStatus) {
		return field(prefix+".implementationStatus", "unsupported status %q", metric.ImplementationStatus)
	}
	if metric.PrivacyClass != PrivacyOperationalNonidentifying {
		return field(prefix+".privacyClass", "must be operational_nonidentifying")
	}
	if len(metric.Producers) == 0 {
		return field(prefix+".producers", "at least one producer is required")
	}
	if err := validateRefs(metric.TestRefs, prefix+".testRefs", references); err != nil {
		return err
	}
	if err := validateRefs(metric.EvidenceRefs, prefix+".evidenceRefs", references); err != nil {
		return err
	}
	seenQueries := map[string]bool{}
	for _, id := range metric.QueryRefs {
		if !consumerIDs[id] {
			return field(prefix+".queryRefs", "unknown consumer query %q", id)
		}
		if seenQueries[id] {
			return field(prefix+".queryRefs", "duplicate query reference %q", id)
		}
		seenQueries[id] = true
	}
	seenProducers := map[ProducerService]bool{}
	for i := range metric.Producers {
		producer := &metric.Producers[i]
		if seenProducers[producer.Service] {
			return field(fmt.Sprintf("%s.producers[%d].service", prefix, i), "duplicate producer %s", producer.Service)
		}
		seenProducers[producer.Service] = true
		if err := validateProducer(metric, producer, i, prefix, buckets, references); err != nil {
			return err
		}
	}
	if err := validateProducerResourceIdentity(metric, prefix); err != nil {
		return err
	}
	return validateApprovedMetricSemantics(metric, prefix)
}

func validateTypeAndName(metric *MetricDefinition, prefix string) error {
	name := metric.PrometheusName
	requireSuffix := func(suffix string) error {
		if !strings.HasSuffix(name, suffix) {
			return field(prefix+".prometheusName", "%s %s metric must end in %s", metric.Unit, metric.SemanticType, suffix)
		}
		return nil
	}
	switch metric.SemanticType {
	case SemanticCounter:
		switch metric.Unit {
		case UnitSeconds:
			return requireSuffix("_seconds_total")
		case UnitBytes:
			return requireSuffix("_bytes_total")
		default:
			return requireSuffix("_total")
		}
	case SemanticHistogram:
		if metric.BucketSet == "" {
			return field(prefix+".bucketSet", "is required for histogram")
		}
		if metric.Unit == UnitSeconds {
			return requireSuffix("_seconds")
		}
		if metric.Unit == UnitBytes {
			return requireSuffix("_bytes")
		}
	case SemanticGauge, SemanticUpDownCounter:
		if metric.Unit == UnitSeconds {
			return requireSuffix("_seconds")
		}
		if metric.Unit == UnitBytes {
			return requireSuffix("_bytes")
		}
	default:
		return field(prefix+".semanticType", "unsupported semanticType %q", metric.SemanticType)
	}
	return nil
}

func validateAggregation(metric *MetricDefinition, prefix string) error {
	a := metric.Aggregation
	validCross := map[string]bool{"sum": true, "max": true, "last_value": true, "diagnostic_only": true}
	validRate := map[string]bool{"sum": true, "not_applicable": true}
	validCurrent := map[string]bool{"sum": true, "max": true, "last_value": true, "diagnostic_only": true, "not_applicable": true}
	if !validCross[a.CrossPod] || !validRate[a.Rate] || !validCurrent[a.CurrentState] {
		return field(prefix+".aggregation", "unsupported crossPod/rate/currentState aggregation")
	}
	if a.Quantile != "histogram_buckets" && a.Quantile != "not_applicable" {
		return field(prefix+".aggregation.quantile", "must be histogram_buckets or not_applicable")
	}
	switch metric.SemanticType {
	case SemanticCounter:
		if a.CrossPod != "sum" || a.Rate != "sum" || a.CurrentState != "not_applicable" || a.Quantile != "not_applicable" {
			return field(prefix+".aggregation", "counters use sum rates and no current-state/quantile aggregation")
		}
	case SemanticHistogram:
		if a.CrossPod != "sum" || a.Rate != "sum" || a.CurrentState != "not_applicable" || a.Quantile != "histogram_buckets" {
			return field(prefix+".aggregation", "histograms use summed bucket rates and histogram_buckets quantiles")
		}
	default:
		if a.Rate != "not_applicable" || a.Quantile != "not_applicable" {
			return field(prefix+".aggregation", "gauges do not use rate or quantile aggregation")
		}
	}
	return nil
}

func validateProducer(metric *MetricDefinition, producer *ProducerContract, index int, prefix string, buckets map[string]BucketSet, references map[string]Reference) error {
	p := fmt.Sprintf("%s.producers[%d]", prefix, index)
	if !validProducer(producer.Service) || strings.TrimSpace(producer.Owner) == "" {
		return field(p+".owner", "valid service and owner are required")
	}
	if !validRelativePath(producer.Package) || strings.TrimSpace(producer.Observation) == "" {
		return field(p+".package", "safe package and observation are required")
	}
	if !validImplementationStatus(producer.ImplementationStatus) {
		return field(p+".implementationStatus", "unsupported status %q", producer.ImplementationStatus)
	}
	if err := validateExposure(producer, p); err != nil {
		return err
	}
	if err := validateRefs(producer.TestRefs, p+".testRefs", references); err != nil {
		return err
	}
	if err := validateRefs(producer.EvidenceRefs, p+".evidenceRefs", references); err != nil {
		return err
	}
	bound, err := effectiveAttributeBound(metric.Attributes, producer.AttributeOverrides, p)
	if err != nil {
		return err
	}
	if producer.LabelCardinality <= 0 || float64(producer.LabelCardinality) > bound {
		return field(p+".labelCardinality", "must be positive and within the finite attribute bound %.0f", bound)
	}
	expected := producer.LabelCardinality
	if metric.SemanticType == SemanticHistogram {
		expected *= len(buckets[metric.BucketSet].Boundaries) + 3
	}
	if producer.EstimatedActiveSeries != expected {
		return field(p+".estimatedActiveSeries", "must be labelCardinality × histogram output = %d", expected)
	}
	return nil
}

func validateExposure(producer *ProducerContract, prefix string) error {
	e := producer.Exposure
	if e.RuntimeCatalogDownload {
		return field(prefix+".exposure.runtimeCatalogDownload", "services never download the catalog")
	}
	if e.PublicExposureAllowed {
		return field(prefix+".exposure.publicExposureAllowed", "metrics must remain private")
	}
	if (producer.Service == ProducerAgent || producer.Service == ProducerTunnelAgent) && e.CentralExportAllowed {
		return field(prefix+".exposure.centralExportAllowed", "tenant telemetry cannot be centrally exported")
	}
	if len(e.Protocols) == 0 {
		return field(prefix+".exposure.protocols", "at least one exposure protocol is required")
	}
	seen := map[string]bool{}
	for _, protocol := range e.Protocols {
		if (protocol != "prometheus" && protocol != "otlp") || seen[protocol] {
			return field(prefix+".exposure.protocols", "unsupported or duplicate protocol %q", protocol)
		}
		seen[protocol] = true
	}
	if !seen["prometheus"] {
		return field(prefix+".exposure.protocols", "prometheus is required")
	}
	if (producer.Service == ProducerAgent || producer.Service == ProducerTunnelAgent) && seen["otlp"] {
		return field(prefix+".exposure.protocols", "tenant agents cannot export OTLP")
	}
	wantListener := map[ProducerService]string{
		ProducerServer: ":9090", ProducerKubeproxy: ":9090", ProducerAgent: ":8080", ProducerTunnelAgent: ":8083",
		ProducerExtensionSDK: "deployer_configured", ProducerReferenceExtension: "deployer_configured",
	}[producer.Service]
	wantVisibility := map[ProducerService]string{
		ProducerServer: "central_private", ProducerKubeproxy: "central_private", ProducerAgent: "tenant_local", ProducerTunnelAgent: "tenant_local",
		ProducerExtensionSDK: "extension_local", ProducerReferenceExtension: "extension_local",
	}[producer.Service]
	if e.Listener != wantListener || e.Visibility != wantVisibility || e.Path != "/metrics" {
		return field(prefix+".exposure", "listener/visibility/path do not match the producer contract")
	}
	wantDisabled := producer.Service == ProducerExtensionSDK || producer.Service == ProducerReferenceExtension
	if e.DisabledByDefault != wantDisabled {
		return field(prefix+".exposure.disabledByDefault", "does not match the producer contract")
	}
	if producer.Service == ProducerTunnelAgent && e.HealthListener != ":8082" {
		return field(prefix+".exposure.healthListener", "must be :8082")
	}
	if producer.Service != ProducerTunnelAgent && e.HealthListener != "" {
		return field(prefix+".exposure.healthListener", "is only valid for tunnel-agent")
	}
	return nil
}

func validateAttributes(attributes []AttributeDefinition, prefix string) error {
	seen := map[string]bool{}
	for i, attribute := range attributes {
		p := fmt.Sprintf("%s[%d]", prefix, i)
		normalized := normalizeAttributeName(attribute.Name)
		if !otelPattern.MatchString(attribute.Name) {
			return field(p+".name", "invalid attribute name %q", attribute.Name)
		}
		if forbiddenAttrExact[normalized] {
			return field(p+".name", "forbidden attribute %q", attribute.Name)
		}
		if (strings.HasPrefix(normalized, "k8s") || strings.HasPrefix(normalized, "kubernetes")) && strings.HasSuffix(normalized, "name") {
			return field(p+".name", "forbidden unbounded Kubernetes name %q", attribute.Name)
		}
		for _, forbidden := range forbiddenAttr {
			if normalized == forbidden || strings.Contains(normalized, forbidden) {
				return field(p+".name", "forbidden attribute %q", attribute.Name)
			}
		}
		if seen[attribute.Name] || attribute.Name == "" {
			return field(p+".name", "duplicate or empty attribute %q", attribute.Name)
		}
		seen[attribute.Name] = true
		if len(attribute.Values) == 0 {
			return field(p+".values", "a finite allowlist is required")
		}
		values := map[string]bool{}
		for _, value := range attribute.Values {
			if values[value] {
				return field(p+".values", "duplicate value %q", value)
			}
			values[value] = true
			if err := validateAttributeValue(attribute.Name, value); err != nil {
				return field(p+".values", "%v", err)
			}
		}
	}
	return nil
}

func validateAttributeValue(name, value string) error {
	if strings.TrimSpace(value) != value || value == "" || strings.ContainsAny(value, "\r\n\t ") {
		return fmt.Errorf("value %q is empty or contains whitespace", value)
	}
	if strings.Contains(value, "://") {
		return fmt.Errorf("raw URL value %q is forbidden", value)
	}
	lower := strings.ToLower(value)
	if name != "http.route" && lower != "token_rotation" && (strings.Contains(lower, "bearer ") || strings.Contains(lower, "secret") || strings.Contains(lower, "token")) {
		return fmt.Errorf("token/secret value %q is forbidden", value)
	}
	if name != "http.route" {
		if strings.HasPrefix(value, "/") {
			return fmt.Errorf("raw path value %q is forbidden", value)
		}
		if strings.ContainsAny(value, "{}") {
			return fmt.Errorf("payload or template value %q is forbidden outside http.route", value)
		}
		return nil
	}
	if value == "other" {
		return nil
	}
	if strings.ContainsAny(value, "?#\\") {
		return fmt.Errorf("raw query, fragment, or path separator in route %q is forbidden", value)
	}
	if !strings.HasPrefix(value, "/") || strings.HasPrefix(value, "//") {
		return fmt.Errorf("route %q must be a normalized route template or other", value)
	}
	if strings.Contains(value, "/tenants/") && !strings.Contains(value, "{org}") {
		return fmt.Errorf("route %q contains a concrete tenant instead of {org}", value)
	}
	if strings.Contains(value, "/clusters/") && !strings.Contains(value, "{id}") && !strings.Contains(value, "{cluster}") {
		return fmt.Errorf("route %q contains a concrete cluster instead of an approved placeholder", value)
	}
	return nil
}

func normalizeAttributeName(value string) string {
	return strings.NewReplacer(".", "", "_", "", "-", "").Replace(strings.ToLower(value))
}

func validateResourceAttributes(attributes []ResourceAttributeDefinition, prefix string) error {
	if len(attributes) != 4 {
		return field(prefix+".resourceAttributes", "exactly four approved resource attributes are required")
	}
	want := map[string]string{
		"service.name": "constant", "service.version": "build", "service.instance.id": "deployment_instance", "deployment.environment.name": "deployment_config",
	}
	seen := map[string]bool{}
	for i, attribute := range attributes {
		source, ok := want[attribute.Name]
		if !ok || seen[attribute.Name] {
			return field(fmt.Sprintf("%s.resourceAttributes[%d]", prefix, i), "unapproved resourceAttributes name %q", attribute.Name)
		}
		seen[attribute.Name] = true
		if attribute.Source != source || attribute.Cardinality != 1 {
			return field(fmt.Sprintf("%s.resourceAttributes[%d]", prefix, i), "source/cardinality must be %s/1", source)
		}
		if (attribute.Name == "service.name" || attribute.Name == "deployment.environment.name") && len(attribute.Values) == 0 {
			return field(fmt.Sprintf("%s.resourceAttributes[%d].values", prefix, i), "finite values are required")
		}
		for _, value := range attribute.Values {
			if strings.TrimSpace(value) != value || value == "" || strings.ContainsAny(value, "\r\n\t ") {
				return field(fmt.Sprintf("%s.resourceAttributes[%d].values", prefix, i), "invalid value %q", value)
			}
		}
	}
	return nil
}

func producerServiceName(service ProducerService) string {
	switch service {
	case ProducerServer:
		return "inari-server"
	case ProducerAgent:
		return "inari-agent"
	case ProducerTunnelAgent:
		return "inari-tunnel-agent"
	case ProducerKubeproxy:
		return "inari-kubeproxy"
	case ProducerExtensionSDK, ProducerReferenceExtension:
		return "inari-ext-argocd"
	}
	return ""
}

func validateProducerResourceIdentity(metric *MetricDefinition, prefix string) error {
	expected := map[string]bool{}
	var ordered []string
	for _, producer := range metric.Producers {
		name := producerServiceName(producer.Service)
		if name == "" {
			return field(prefix+".producers", "unsupported producer %q", producer.Service)
		}
		if !expected[name] {
			ordered = append(ordered, name)
		}
		expected[name] = true
	}
	for _, attribute := range metric.ResourceAttributes {
		if attribute.Name != "service.name" {
			continue
		}
		actual := map[string]bool{}
		for _, value := range attribute.Values {
			if actual[value] {
				return field(prefix+".resourceAttributes", "duplicate service.name value %q", value)
			}
			actual[value] = true
			if !expected[value] {
				return field(prefix+".resourceAttributes", "service.name %q is not emitted by a declared producer", value)
			}
		}
		if len(actual) != len(expected) {
			return field(prefix+".resourceAttributes", "service.name values must exactly match producer identities %v", ordered)
		}
		return nil
	}
	return field(prefix+".resourceAttributes", "service.name is required")
}

func effectiveAttributeBound(base, overrides []AttributeDefinition, prefix string) (float64, error) {
	if err := validateAttributes(overrides, prefix+".attributeOverrides"); err != nil {
		return 0, err
	}
	overrideByName := map[string]AttributeDefinition{}
	baseByName := map[string]AttributeDefinition{}
	for _, attribute := range base {
		baseByName[attribute.Name] = attribute
	}
	for _, override := range overrides {
		original, ok := baseByName[override.Name]
		if !ok {
			return 0, field(prefix+".attributeOverrides", "unknown attribute %q", override.Name)
		}
		allowed := map[string]bool{}
		for _, value := range original.Values {
			allowed[value] = true
		}
		for _, value := range override.Values {
			if !allowed[value] {
				return 0, field(prefix+".attributeOverrides", "value %q is outside the metric allowlist", value)
			}
		}
		overrideByName[override.Name] = override
	}
	bound := 1.0
	for _, attribute := range base {
		cardinality := len(attribute.Values)
		if override, ok := overrideByName[attribute.Name]; ok {
			cardinality = len(override.Values)
		}
		if !attribute.Required {
			cardinality++
		}
		bound *= float64(cardinality)
		if bound > 1e12 {
			return 1e12, nil
		}
	}
	return bound, nil
}

func validateRefs(refs []Reference, prefix string, registry map[string]Reference) error {
	if len(refs) == 0 {
		return field(prefix, "at least one reference is required")
	}
	for i, ref := range refs {
		p := fmt.Sprintf("%s[%d]", prefix, i)
		if !idPattern.MatchString(ref.ID) || !validRepository(ref.Repository) || !validRelativePath(ref.Path) {
			return field(p+".path", "valid ID, repository, and safe relative path are required")
		}
		if ref.Status != ReferenceExisting && ref.Status != ReferencePlanned {
			return field(p+".status", "must be existing or planned")
		}
		if previous, ok := registry[ref.ID]; ok && !reflect.DeepEqual(previous, ref) {
			return field(p+".id", "conflicting reference ID %q", ref.ID)
		}
		registry[ref.ID] = ref
	}
	return nil
}

func validRepository(value string) bool {
	return value != "." && value != ".." && repositoryPattern.MatchString(value)
}

func validRelativePath(value string) bool {
	return value != "" && value != "." && value == path.Clean(value) && !strings.HasPrefix(value, "/") && !strings.Contains(value, "\\") && value != ".." && !strings.HasPrefix(value, "../")
}

func validateConsumer(consumer ConsumerReference, index int) error {
	prefix := fmt.Sprintf("consumers[%d]", index)
	if !idPattern.MatchString(consumer.ID) || !validRepository(consumer.Repository) || !validRelativePath(consumer.Path) {
		return field(prefix+".path", "valid ID, repository, and safe path are required")
	}
	validKinds := map[string]bool{"prometheus_rule": true, "go_query": true, "go_test": true, "markdown": true, "historical_decision": true, "producer": true, "dependency_excluded": true}
	validActions := map[string]bool{"verify": true, "update_expectations": true, "replace_query": true, "exclude_dependency": true, "producer_evidence": true}
	if !validKinds[consumer.Kind] || !validActions[consumer.Action] || !wavePattern.MatchString(consumer.OwningWave) {
		return field(prefix, "invalid kind/action/owningWave")
	}
	if len(consumer.CurrentNames) == 0 || (len(consumer.RequiredMetricIDs) == 0 && consumer.Action != "exclude_dependency") {
		return field(prefix, "currentNames and requiredMetricIds are required")
	}
	return nil
}

func validateQueryExpression(query string, metrics map[string]MetricDefinition) error {
	if averageQueryRE.MatchString(query) {
		return fmt.Errorf("percentile averages are forbidden")
	}
	matches := queryNameRE.FindAllString(query, -1)
	if len(matches) == 0 {
		return fmt.Errorf("no catalog metric name found")
	}
	found := 0
	for _, match := range matches {
		if match == "http_request_method" || match == "http_route" || match == "http_response_status_code" {
			continue
		}
		found++
		base := match
		for _, suffix := range []string{"_bucket", "_count", "_sum"} {
			base = strings.TrimSuffix(base, suffix)
		}
		if _, ok := metrics[base]; !ok {
			return fmt.Errorf("unknown metric %q in query", match)
		}
	}
	if found == 0 {
		return fmt.Errorf("no catalog metric name found")
	}
	if strings.Contains(query, "histogram_quantile") && (!strings.Contains(query, "_bucket") || !strings.Contains(query, "by (le")) {
		return fmt.Errorf("histogram_quantile must aggregate _bucket series by le")
	}
	return nil
}

func validateQueryMetricSet(query string, declaredIDs []string, metricByID, metricByProm map[string]MetricDefinition) error {
	declared := map[string]bool{}
	for _, id := range declaredIDs {
		if declared[id] {
			return fmt.Errorf("duplicate declared metric %q", id)
		}
		if _, ok := metricByID[id]; !ok {
			return fmt.Errorf("unknown metric %q", id)
		}
		declared[id] = true
	}
	actual := map[string]bool{}
	for _, match := range queryNameRE.FindAllString(query, -1) {
		if match == "http_request_method" || match == "http_route" || match == "http_response_status_code" {
			continue
		}
		base := match
		for _, suffix := range []string{"_bucket", "_count", "_sum"} {
			base = strings.TrimSuffix(base, suffix)
		}
		metric, ok := metricByProm[base]
		if !ok {
			return fmt.Errorf("unknown metric %q in query", match)
		}
		actual[metric.ID] = true
		if !declared[metric.ID] {
			return fmt.Errorf("expression uses undeclared metric %q", metric.ID)
		}
	}
	for id := range declared {
		if !actual[id] {
			return fmt.Errorf("declared metric %q is not used by the expression", id)
		}
	}
	return nil
}

func validateApprovedMetricSemantics(metric *MetricDefinition, prefix string) error {
	switch metric.OTelName {
	case "inari.agent.sessions.active":
		if metric.SemanticType != SemanticGauge || metric.Aggregation.CrossPod != "max" {
			return field(prefix+".aggregation", "global DB-backed agent sessions must be a gauge aggregated with max")
		}
	case "inari.agent.sessions.local":
		if metric.Aggregation.CrossPod != "diagnostic_only" || metric.Aggregation.CurrentState != "diagnostic_only" {
			return field(prefix+".aggregation", "local sessions are diagnostic_only")
		}
	case "inari.kubeproxy.tunnel.sessions.active", "inari.kubeproxy.connections.active":
		if metric.SemanticType != SemanticGauge {
			return field(prefix+".semanticType", "active kubeproxy state must be a gauge")
		}
	case "inari.db.pool.acquires", "inari.db.pool.acquire_duration", "inari.db.pool.empty_acquires", "inari.db.pool.canceled_acquires":
		if metric.SemanticType != SemanticCounter {
			return field(prefix+".semanticType", "DB-pool cumulative values must be counters")
		}
	}
	return nil
}

func validProducer(service ProducerService) bool {
	switch service {
	case ProducerServer, ProducerAgent, ProducerTunnelAgent, ProducerKubeproxy, ProducerExtensionSDK, ProducerReferenceExtension:
		return true
	}
	return false
}

func validUnit(unit Unit) bool {
	return unit == UnitDimensionless || unit == UnitSeconds || unit == UnitBytes
}

func validImplementationStatus(status ImplementationStatus) bool {
	switch status {
	case ImplementationExisting, ImplementationRenamed, ImplementationRetyped, ImplementationPlanned:
		return true
	}
	return false
}

func (c *SLOCatalog) Validate() error {
	if c == nil {
		return field("sloCatalog", "is required")
	}
	if c.APIVersion != APIVersion {
		return field("apiVersion", "must be %q", APIVersion)
	}
	if c.Kind != SLOCatalogKind {
		return field("kind", "must be %q", SLOCatalogKind)
	}
	if c.Version != "v1" {
		return field("version", "must be v1")
	}
	queries := map[string]bool{}
	for i, query := range c.Queries {
		prefix := fmt.Sprintf("queries[%d]", i)
		if queries[query.ID] {
			return field(prefix+".id", "duplicate query %q", query.ID)
		}
		queries[query.ID] = true
		if !idPattern.MatchString(query.ID) || strings.TrimSpace(query.Expression) == "" || !validProducer(query.ProducerService) {
			return field(prefix, "valid id, expression, and producerService are required")
		}
		if !validEvaluation(query.Source) {
			return field(prefix+".source", "unsupported evaluation source %q", query.Source)
		}
		if (query.Source == EvaluationRealRequestRatio || query.Source == EvaluationHistogramQuantile) && len(query.MetricIDs) == 0 {
			return field(prefix+".metricIds", "real-request queries require metric IDs")
		}
		if err := validateStringSet(query.MetricIDs, prefix+".metricIds"); err != nil {
			return err
		}
	}
	sloIDs := map[string]bool{}
	references := map[string]Reference{}
	for i := range c.SLOs {
		slo := &c.SLOs[i]
		prefix := fmt.Sprintf("slos[%d]", i)
		if sloIDs[slo.ID] {
			return field(prefix+".id", "duplicate SLO %q", slo.ID)
		}
		sloIDs[slo.ID] = true
		if err := validateSLO(slo, prefix, queries, references); err != nil {
			return err
		}
	}
	return nil
}

func validateSLO(slo *SLODefinition, prefix string, queries map[string]bool, references map[string]Reference) error {
	if !idPattern.MatchString(slo.ID) || strings.TrimSpace(slo.Journey) == "" || strings.TrimSpace(slo.Scope) == "" {
		return field(prefix, "valid id, journey, and scope are required")
	}
	if !validEvaluation(slo.Evaluation) {
		return field(prefix+".evaluation", "unsupported evaluation %q", slo.Evaluation)
	}
	if slo.Exclusions == nil {
		return field(prefix+".exclusions", "must be explicit")
	}
	if err := validateStringSet(slo.MetricIDs, prefix+".metricIds"); err != nil {
		return err
	}
	if len(slo.Components) == 0 {
		return field(prefix+".components", "at least one component is required")
	}
	components := map[string]bool{}
	for i, component := range slo.Components {
		p := fmt.Sprintf("%s.components[%d]", prefix, i)
		if components[component.ID] || !idPattern.MatchString(component.ID) {
			return field(p+".id", "duplicate or invalid component %q", component.ID)
		}
		components[component.ID] = true
		if strings.TrimSpace(component.GoodEvents) == "" || strings.TrimSpace(component.TotalEvents) == "" {
			return field(p, "goodEvents and totalEvents are required")
		}
		if len(component.MetricIDs) == 0 && slo.Evaluation != EvaluationExternalEvidence {
			return field(p+".metricIds", "at least one metric is required")
		}
		if err := validateStringSet(component.MetricIDs, p+".metricIds"); err != nil {
			return err
		}
		for _, id := range component.QueryRefs {
			if !queries[id] {
				return field(p+".queryRefs", "unknown query %q", id)
			}
		}
	}
	for _, id := range slo.QueryRefs {
		if !queries[id] {
			return field(prefix+".queryRefs", "unknown query %q", id)
		}
	}
	if err := validateSLOTarget(slo, prefix); err != nil {
		return err
	}
	if err := validateSampleGates(slo, prefix); err != nil {
		return err
	}
	if err := validateSynthetic(slo.Synthetic, prefix); err != nil {
		return err
	}
	return validateRefs(slo.EvidenceRefs, prefix+".evidenceRefs", references)
}

func validateSLOTarget(slo *SLODefinition, prefix string) error {
	target := slo.Target
	if strings.TrimSpace(target.Window) == "" {
		return field(prefix+".target.window", "is required")
	}
	validStatus := map[string]bool{"existing_target_new_sli": true, "existing_load_gate": true, "existing_evidence_gate": true, "measurement_only": true}
	if !validStatus[slo.Status] {
		return field(prefix+".status", "unsupported status %q", slo.Status)
	}
	if slo.Status != "existing_target_new_sli" && slo.RollingSLOApproved {
		return field(prefix+".rollingSloApproved", "load/evidence/measurement gates are not rolling SLO approvals")
	}
	if slo.Status == "existing_target_new_sli" && !slo.RollingSLOApproved {
		return field(prefix+".rollingSloApproved", "existing 30-day availability targets must be explicitly approved")
	}
	if target.AvailabilityRatio != nil && (math.IsNaN(*target.AvailabilityRatio) || math.IsInf(*target.AvailabilityRatio, 0) || *target.AvailabilityRatio <= 0 || *target.AvailabilityRatio > 1) {
		return field(prefix+".target.availabilityRatio", "must be finite and in (0,1]")
	}
	if target.FailureRatioMax != nil && (math.IsNaN(*target.FailureRatioMax) || math.IsInf(*target.FailureRatioMax, 0) || *target.FailureRatioMax < 0 || *target.FailureRatioMax > 1) {
		return field(prefix+".target.failureRatioMax", "must be finite and in [0,1]")
	}
	for i, latency := range target.Latency {
		validPercentile := map[string]bool{"p50": true, "p95": true, "p99": true, "max": true, "per_event": true, "fleet": true}
		if !validPercentile[latency.Percentile] || math.IsNaN(latency.ThresholdSeconds) || math.IsInf(latency.ThresholdSeconds, 0) || latency.ThresholdSeconds <= 0 || strings.TrimSpace(latency.Scenario) == "" {
			return field(fmt.Sprintf("%s.target.latency[%d]", prefix, i), "invalid percentile, finite threshold, or scenario")
		}
	}
	if target.RPOSeconds != nil && *target.RPOSeconds <= 0 {
		return field(prefix+".target.rpoSeconds", "must be positive")
	}
	if target.RTOSeconds != nil && *target.RTOSeconds <= 0 {
		return field(prefix+".target.rtoSeconds", "must be positive")
	}
	if slo.Evaluation == EvaluationRealRequestRatio && target.AvailabilityRatio == nil {
		return field(prefix+".target.availabilityRatio", "is required for real_request_ratio")
	}
	if slo.Evaluation == EvaluationHistogramQuantile && len(target.Latency) == 0 {
		return field(prefix+".target.latency", "is required for histogram_quantile")
	}
	if slo.Evaluation == EvaluationExternalEvidence && len(target.Latency) == 0 && (target.RPOSeconds == nil || target.RTOSeconds == nil) {
		return field(prefix+".target", "external evidence requires latency or RPO/RTO objectives")
	}
	if slo.Evaluation == EvaluationMeasurementOnly {
		if target.AvailabilityRatio != nil || target.FailureRatioMax != nil || len(target.Latency) != 0 || target.RPOSeconds != nil || target.RTOSeconds != nil {
			return field(prefix+".target", "measurement_only cannot invent a numeric availability SLO")
		}
	}
	return nil
}

func validateSampleGates(slo *SLODefinition, prefix string) error {
	gates := slo.SampleGates
	if gates.CollectionAbsent != "unknown" {
		return field(prefix+".sampleGates.collectionAbsent", "collection absence must be unknown")
	}
	if slo.Evaluation == EvaluationRealRequestRatio || slo.Evaluation == EvaluationHistogramQuantile {
		want := []string{"5m", "1h", "2h", "1d"}
		if len(gates.ShortWindows) != len(want) {
			return field(prefix+".sampleGates.shortWindows", "windows 5m,1h,2h,1d are required")
		}
		for i, window := range want {
			if gates.ShortWindows[i].Window != window {
				return field(fmt.Sprintf("%s.sampleGates.shortWindows[%d]", prefix, i), "window must be %s", window)
			}
			if gates.ShortWindows[i].MinimumValidEvents != 30 {
				return field(fmt.Sprintf("%s.sampleGates.shortWindows[%d]", prefix, i), "minimum valid events must be 30")
			}
		}
		if gates.RollingWindow.Window != "30d" || gates.RollingWindow.MinimumValidEvents != 1000 {
			return field(prefix+".sampleGates.rollingWindow", "30d evaluation requires 1000 valid events")
		}
		if gates.BelowMinimum != "insufficient_data" {
			return field(prefix+".sampleGates.belowMinimum", "must be insufficient_data")
		}
		return nil
	}
	if len(gates.ShortWindows) != 0 || gates.RollingWindow.Window != "not_applicable" || gates.RollingWindow.MinimumValidEvents != 0 || gates.BelowMinimum != "not_applicable" {
		return field(prefix+".sampleGates", "real-request gates are not_applicable for external/measurement evaluations")
	}
	return nil
}

func validateSynthetic(synthetic SyntheticRecommendation, prefix string) error {
	if !synthetic.Independent {
		return field(prefix+".synthetic.independent", "synthetics must be independent")
	}
	if synthetic.RatioSharing != "forbidden" {
		return field(prefix+".synthetic.ratioSharing", "synthetic/real ratio sharing is forbidden")
	}
	if synthetic.Deployed {
		return field(prefix+".synthetic.deployed", "Phase 0 does not deploy probes")
	}
	if synthetic.Recommended && (synthetic.IntervalSeconds != 60 || len(synthetic.Journeys) == 0) {
		return field(prefix+".synthetic", "recommended critical journeys require a 60 second interval and journey IDs")
	}
	if !synthetic.Recommended && (synthetic.IntervalSeconds != 0 || len(synthetic.Journeys) != 0) {
		return field(prefix+".synthetic", "non-recommended synthetics must not define an interval or journeys")
	}
	return nil
}

func validateSharedQueryProducer(expression string, metric MetricDefinition, producer ProducerService) error {
	expectedName := producerServiceName(producer)
	selector := fmt.Sprintf("service_name=%q", expectedName)
	occurrenceRE := regexp.MustCompile(`\b` + regexp.QuoteMeta(metric.PrometheusName) + `(?:_bucket|_count|_sum)?\b(?:\{([^}]*)\})?`)
	matches := occurrenceRE.FindAllStringSubmatch(expression, -1)
	if len(matches) == 0 {
		return fmt.Errorf("shared metric %q requires producer selector %s", metric.ID, selector)
	}
	for _, match := range matches {
		selectors := serviceSelectorRE.FindAllStringSubmatch(match[1], -1)
		if len(selectors) != 1 || selectors[0][1] != "=" || selectors[0][2] != expectedName {
			return fmt.Errorf("shared metric %q requires exactly producer selector %s on every occurrence", metric.ID, selector)
		}
	}
	return nil
}

func ValidateCatalogs(metrics *MetricCatalog, slos *SLOCatalog) error {
	if err := metrics.Validate(); err != nil {
		return err
	}
	if err := slos.Validate(); err != nil {
		return err
	}
	metricByID := map[string]MetricDefinition{}
	metricByProm := map[string]MetricDefinition{}
	for _, metric := range metrics.Metrics {
		metricByID[metric.ID] = metric
		metricByProm[metric.PrometheusName] = metric
	}
	allowedByQuery := map[string]map[string]bool{}
	for i, slo := range slos.SLOs {
		for _, id := range slo.MetricIDs {
			if _, ok := metricByID[id]; !ok {
				return field(fmt.Sprintf("slos[%d].metricIds", i), "unknown metric %q", id)
			}
		}
		allow := func(queryID string, componentMetricIDs []string) {
			if allowedByQuery[queryID] == nil {
				allowedByQuery[queryID] = map[string]bool{}
			}
			for _, id := range slo.MetricIDs {
				allowedByQuery[queryID][id] = true
			}
			for _, id := range componentMetricIDs {
				allowedByQuery[queryID][id] = true
			}
		}
		for _, id := range slo.QueryRefs {
			allow(id, nil)
		}
		for j, component := range slo.Components {
			for _, id := range component.MetricIDs {
				if _, ok := metricByID[id]; !ok {
					return field(fmt.Sprintf("slos[%d].components[%d].metricIds", i, j), "unknown metric %q", id)
				}
			}
			for _, id := range component.QueryRefs {
				allow(id, component.MetricIDs)
			}
		}
	}
	for i, query := range slos.Queries {
		prefix := fmt.Sprintf("queries[%d]", i)
		if allowedByQuery[query.ID] == nil {
			return field(prefix+".id", "query is not referenced by an SLO component")
		}
		if query.Source != EvaluationExternalSynthetic && strings.Contains(strings.ToLower(query.Expression), "synthetic") {
			return field(prefix+".expression", "synthetic and real-request ratios must remain independent")
		}
		if query.Source == EvaluationExternalSynthetic && len(query.MetricIDs) != 0 {
			return field(prefix+".metricIds", "external synthetic queries cannot reuse real-request metrics")
		}
		if query.Source == EvaluationHistogramQuantile && !strings.Contains(query.Expression, "histogram_quantile") {
			return field(prefix+".expression", "histogram_quantile query is required")
		}
		if len(query.MetricIDs) != 0 {
			if err := validateQueryExpression(query.Expression, metricByProm); err != nil {
				return field(prefix+".expression", "%v", err)
			}
			if err := validateQueryMetricSet(query.Expression, query.MetricIDs, metricByID, metricByProm); err != nil {
				return field(prefix+".expression", "%v", err)
			}
		}
		for _, id := range query.MetricIDs {
			metric, ok := metricByID[id]
			if !ok {
				return field(prefix+".metricIds", "unknown metric %q", id)
			}
			if !allowedByQuery[query.ID][id] {
				return field(prefix+".metricIds", "metric %q is not used by the referencing SLO component", id)
			}
			producerOK := false
			for _, producer := range metric.Producers {
				if producer.Service == query.ProducerService {
					producerOK = true
				}
			}
			if !producerOK {
				return field(prefix+".producerService", "producer %s does not emit metric %q", query.ProducerService, id)
			}
			if len(metric.Producers) > 1 {
				if err := validateSharedQueryProducer(query.Expression, metric, query.ProducerService); err != nil {
					return field(prefix+".expression", "%v", err)
				}
			}
		}
	}
	return nil
}

func validateStringSet(values []string, prefix string) error {
	seen := map[string]bool{}
	for _, value := range values {
		if value == "" || seen[value] {
			return field(prefix, "empty or duplicate value %q", value)
		}
		seen[value] = true
	}
	return nil
}

func validEvaluation(evaluation EvaluationKind) bool {
	switch evaluation {
	case EvaluationRealRequestRatio, EvaluationHistogramQuantile, EvaluationExternalSynthetic, EvaluationExternalEvidence, EvaluationMeasurementOnly:
		return true
	}
	return false
}
