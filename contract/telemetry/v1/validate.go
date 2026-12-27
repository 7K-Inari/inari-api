package telemetry

import "fmt"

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
	return nil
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
	return nil
}

func ValidateCatalogs(metrics *MetricCatalog, slos *SLOCatalog) error {
	if err := metrics.Validate(); err != nil {
		return err
	}
	return slos.Validate()
}
