// Package telemetry defines the versioned, static metric and SLO catalogs
// shared by Inari service producers and external monitoring consumers.
package telemetry

const (
	APIVersion        = "inari.dev/telemetry/v1"
	MetricCatalogKind = "MetricCatalog"
	SLOCatalogKind    = "SLOCatalog"
)

type SemanticType string

const (
	SemanticCounter       SemanticType = "counter"
	SemanticGauge         SemanticType = "gauge"
	SemanticUpDownCounter SemanticType = "updown_counter"
	SemanticHistogram     SemanticType = "histogram"
)

type Unit string

const (
	UnitDimensionless Unit = "1"
	UnitSeconds       Unit = "s"
	UnitBytes         Unit = "By"
)

type Lifecycle string

const (
	LifecycleStable     Lifecycle = "stable"
	LifecycleDeprecated Lifecycle = "deprecated"
)

type ImplementationStatus string

const (
	ImplementationExisting ImplementationStatus = "existing"
	ImplementationRenamed  ImplementationStatus = "renamed"
	ImplementationRetyped  ImplementationStatus = "retyped"
	ImplementationPlanned  ImplementationStatus = "planned"
)

type PrivacyClass string

const PrivacyOperationalNonidentifying PrivacyClass = "operational_nonidentifying"

type ProducerService string

const (
	ProducerServer             ProducerService = "server"
	ProducerAgent              ProducerService = "agent"
	ProducerTunnelAgent        ProducerService = "tunnel-agent"
	ProducerKubeproxy          ProducerService = "kubeproxy"
	ProducerExtensionSDK       ProducerService = "extension-sdk"
	ProducerReferenceExtension ProducerService = "reference-extension"
)

type ReferenceStatus string

const (
	ReferenceExisting ReferenceStatus = "existing"
	ReferencePlanned  ReferenceStatus = "planned"
)

type Reference struct {
	ID         string          `json:"id" yaml:"id"`
	Repository string          `json:"repository" yaml:"repository"`
	Path       string          `json:"path" yaml:"path"`
	Status     ReferenceStatus `json:"status" yaml:"status"`
	Symbol     string          `json:"symbol,omitempty" yaml:"symbol,omitempty"`
}

type BucketSet struct {
	ID         string    `json:"id" yaml:"id"`
	Unit       Unit      `json:"unit" yaml:"unit"`
	Boundaries []float64 `json:"boundaries" yaml:"boundaries"`
}

type SeriesBudget struct {
	Producer       ProducerService `json:"producer" yaml:"producer"`
	Limit          int             `json:"limit" yaml:"limit"`
	ReservedSeries int             `json:"reservedSeries" yaml:"reservedSeries"`
	Formula        string          `json:"formula" yaml:"formula"`
}

type AttributeDefinition struct {
	Name          string   `json:"name" yaml:"name"`
	Required      bool     `json:"required" yaml:"required"`
	Values        []string `json:"values" yaml:"values"`
	Normalization string   `json:"normalization,omitempty" yaml:"normalization,omitempty"`
}

type ResourceAttributeDefinition struct {
	Name        string   `json:"name" yaml:"name"`
	Source      string   `json:"source" yaml:"source"`
	Cardinality int      `json:"cardinality" yaml:"cardinality"`
	Values      []string `json:"values,omitempty" yaml:"values,omitempty"`
}

type Aggregation struct {
	CrossPod     string `json:"crossPod" yaml:"crossPod"`
	Rate         string `json:"rate" yaml:"rate"`
	CurrentState string `json:"currentState" yaml:"currentState"`
	Quantile     string `json:"quantile" yaml:"quantile"`
}

type ExposureContract struct {
	Protocols              []string `json:"protocols" yaml:"protocols"`
	Visibility             string   `json:"visibility" yaml:"visibility"`
	Listener               string   `json:"listener" yaml:"listener"`
	Path                   string   `json:"path" yaml:"path"`
	HealthListener         string   `json:"healthListener,omitempty" yaml:"healthListener,omitempty"`
	DisabledByDefault      bool     `json:"disabledByDefault" yaml:"disabledByDefault"`
	CentralExportAllowed   bool     `json:"centralExportAllowed" yaml:"centralExportAllowed"`
	RuntimeCatalogDownload bool     `json:"runtimeCatalogDownload" yaml:"runtimeCatalogDownload"`
	PublicExposureAllowed  bool     `json:"publicExposureAllowed" yaml:"publicExposureAllowed"`
}

type ProducerContract struct {
	Service               ProducerService       `json:"service" yaml:"service"`
	Owner                 string                `json:"owner" yaml:"owner"`
	Package               string                `json:"package" yaml:"package"`
	ImplementationStatus  ImplementationStatus  `json:"implementationStatus" yaml:"implementationStatus"`
	Observation           string                `json:"observation" yaml:"observation"`
	AttributeOverrides    []AttributeDefinition `json:"attributeOverrides,omitempty" yaml:"attributeOverrides,omitempty"`
	Exposure              ExposureContract      `json:"exposure" yaml:"exposure"`
	LabelCardinality      int                   `json:"labelCardinality" yaml:"labelCardinality"`
	EstimatedActiveSeries int                   `json:"estimatedActiveSeries" yaml:"estimatedActiveSeries"`
	TestRefs              []Reference           `json:"testRefs" yaml:"testRefs"`
	EvidenceRefs          []Reference           `json:"evidenceRefs" yaml:"evidenceRefs"`
}

type MetricDefinition struct {
	ID                   string                        `json:"id" yaml:"id"`
	Description          string                        `json:"description" yaml:"description"`
	OTelName             string                        `json:"otelName" yaml:"otelName"`
	PrometheusName       string                        `json:"prometheusName" yaml:"prometheusName"`
	SemanticType         SemanticType                  `json:"semanticType" yaml:"semanticType"`
	Unit                 Unit                          `json:"unit" yaml:"unit"`
	BucketSet            string                        `json:"bucketSet,omitempty" yaml:"bucketSet,omitempty"`
	Attributes           []AttributeDefinition         `json:"attributes" yaml:"attributes"`
	ResourceAttributes   []ResourceAttributeDefinition `json:"resourceAttributes" yaml:"resourceAttributes"`
	Aggregation          Aggregation                   `json:"aggregation" yaml:"aggregation"`
	Lifecycle            Lifecycle                     `json:"lifecycle" yaml:"lifecycle"`
	ImplementationStatus ImplementationStatus          `json:"implementationStatus" yaml:"implementationStatus"`
	PrivacyClass         PrivacyClass                  `json:"privacyClass" yaml:"privacyClass"`
	Producers            []ProducerContract            `json:"producers" yaml:"producers"`
	TestRefs             []Reference                   `json:"testRefs" yaml:"testRefs"`
	EvidenceRefs         []Reference                   `json:"evidenceRefs" yaml:"evidenceRefs"`
	QueryRefs            []string                      `json:"queryRefs" yaml:"queryRefs"`
}

type ConsumerReference struct {
	ID                string   `json:"id" yaml:"id"`
	Repository        string   `json:"repository" yaml:"repository"`
	Path              string   `json:"path" yaml:"path"`
	Kind              string   `json:"kind" yaml:"kind"`
	CurrentNames      []string `json:"currentNames" yaml:"currentNames"`
	RequiredMetricIDs []string `json:"requiredMetricIds" yaml:"requiredMetricIds"`
	Action            string   `json:"action" yaml:"action"`
	OwningWave        string   `json:"owningWave" yaml:"owningWave"`
	Query             string   `json:"query,omitempty" yaml:"query,omitempty"`
}

type MetricCatalog struct {
	APIVersion    string              `json:"apiVersion" yaml:"apiVersion"`
	Kind          string              `json:"kind" yaml:"kind"`
	Version       string              `json:"version" yaml:"version"`
	BucketSets    []BucketSet         `json:"bucketSets" yaml:"bucketSets"`
	SeriesBudgets []SeriesBudget      `json:"seriesBudgets" yaml:"seriesBudgets"`
	Metrics       []MetricDefinition  `json:"metrics" yaml:"metrics"`
	Consumers     []ConsumerReference `json:"consumers" yaml:"consumers"`
}

type EvaluationKind string

const (
	EvaluationRealRequestRatio  EvaluationKind = "real_request_ratio"
	EvaluationHistogramQuantile EvaluationKind = "histogram_quantile"
	EvaluationExternalSynthetic EvaluationKind = "external_synthetic"
	EvaluationExternalEvidence  EvaluationKind = "external_evidence"
	EvaluationMeasurementOnly   EvaluationKind = "measurement_only"
)

type LatencyObjective struct {
	Percentile       string  `json:"percentile" yaml:"percentile"`
	ThresholdSeconds float64 `json:"thresholdSeconds" yaml:"thresholdSeconds"`
	Scenario         string  `json:"scenario" yaml:"scenario"`
}

type SLOTarget struct {
	Window            string             `json:"window" yaml:"window"`
	AvailabilityRatio *float64           `json:"availabilityRatio,omitempty" yaml:"availabilityRatio,omitempty"`
	FailureRatioMax   *float64           `json:"failureRatioMax,omitempty" yaml:"failureRatioMax,omitempty"`
	Latency           []LatencyObjective `json:"latency,omitempty" yaml:"latency,omitempty"`
	RPOSeconds        *int               `json:"rpoSeconds,omitempty" yaml:"rpoSeconds,omitempty"`
	RTOSeconds        *int               `json:"rtoSeconds,omitempty" yaml:"rtoSeconds,omitempty"`
}

type SampleWindow struct {
	Window             string `json:"window" yaml:"window"`
	MinimumValidEvents int    `json:"minimumValidEvents" yaml:"minimumValidEvents"`
}

type SampleGates struct {
	ShortWindows     []SampleWindow `json:"shortWindows" yaml:"shortWindows"`
	RollingWindow    SampleWindow   `json:"rollingWindow" yaml:"rollingWindow"`
	BelowMinimum     string         `json:"belowMinimum" yaml:"belowMinimum"`
	CollectionAbsent string         `json:"collectionAbsent" yaml:"collectionAbsent"`
}

type SyntheticRecommendation struct {
	Recommended     bool     `json:"recommended" yaml:"recommended"`
	Independent     bool     `json:"independent" yaml:"independent"`
	IntervalSeconds int      `json:"intervalSeconds" yaml:"intervalSeconds"`
	Journeys        []string `json:"journeys" yaml:"journeys"`
	RatioSharing    string   `json:"ratioSharing" yaml:"ratioSharing"`
	Deployed        bool     `json:"deployed" yaml:"deployed"`
}

type SLIComponent struct {
	ID          string   `json:"id" yaml:"id"`
	GoodEvents  string   `json:"goodEvents" yaml:"goodEvents"`
	TotalEvents string   `json:"totalEvents" yaml:"totalEvents"`
	MetricIDs   []string `json:"metricIds" yaml:"metricIds"`
	QueryRefs   []string `json:"queryRefs" yaml:"queryRefs"`
}

type SLODefinition struct {
	ID                 string                  `json:"id" yaml:"id"`
	Journey            string                  `json:"journey" yaml:"journey"`
	Scope              string                  `json:"scope" yaml:"scope"`
	Exclusions         []string                `json:"exclusions" yaml:"exclusions"`
	Components         []SLIComponent          `json:"components" yaml:"components"`
	MetricIDs          []string                `json:"metricIds" yaml:"metricIds"`
	Evaluation         EvaluationKind          `json:"evaluation" yaml:"evaluation"`
	Target             SLOTarget               `json:"target" yaml:"target"`
	Status             string                  `json:"status" yaml:"status"`
	RollingSLOApproved bool                    `json:"rollingSloApproved" yaml:"rollingSloApproved"`
	SampleGates        SampleGates             `json:"sampleGates" yaml:"sampleGates"`
	Synthetic          SyntheticRecommendation `json:"synthetic" yaml:"synthetic"`
	EvidenceRefs       []Reference             `json:"evidenceRefs" yaml:"evidenceRefs"`
	QueryRefs          []string                `json:"queryRefs" yaml:"queryRefs"`
}

type QueryExample struct {
	ID              string          `json:"id" yaml:"id"`
	Expression      string          `json:"expression" yaml:"expression"`
	Source          EvaluationKind  `json:"source" yaml:"source"`
	ProducerService ProducerService `json:"producerService" yaml:"producerService"`
	MetricIDs       []string        `json:"metricIds" yaml:"metricIds"`
}

type SLOCatalog struct {
	APIVersion string          `json:"apiVersion" yaml:"apiVersion"`
	Kind       string          `json:"kind" yaml:"kind"`
	Version    string          `json:"version" yaml:"version"`
	SLOs       []SLODefinition `json:"slos" yaml:"slos"`
	Queries    []QueryExample  `json:"queries" yaml:"queries"`
}
