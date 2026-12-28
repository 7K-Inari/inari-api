package telemetry_test

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

func compileSchema(t *testing.T, name string) *jsonschema.Schema {
	t.Helper()
	raw, err := os.ReadFile("schema/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var header map[string]any
	if err := json.Unmarshal(raw, &header); err != nil {
		t.Fatalf("invalid schema JSON: %v", err)
	}
	if header["$schema"] == nil || header["$id"] == nil || header["type"] != "object" {
		t.Fatalf("incomplete schema header: %+v", header)
	}
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource(name, document); err != nil {
		t.Fatal(err)
	}
	schema, err := compiler.Compile(name)
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

func validateDocument(t *testing.T, schema *jsonschema.Schema, value any) error {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var document any
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	return schema.Validate(document)
}

func TestJSONSchemasAreValidAndVersioned(t *testing.T) {
	for _, name := range []string{"metric-catalog-v1.schema.json", "slo-catalog-v1.schema.json"} {
		t.Run(name, func(t *testing.T) { compileSchema(t, name) })
	}
}

func TestTypedFixturesMatchJSONSchemas(t *testing.T) {
	if err := validateDocument(t, compileSchema(t, "metric-catalog-v1.schema.json"), validMetricCatalog(t)); err != nil {
		t.Fatalf("valid metric fixture rejected: %v", err)
	}
	if err := validateDocument(t, compileSchema(t, "slo-catalog-v1.schema.json"), validSLOCatalog()); err != nil {
		t.Fatalf("valid SLO fixture rejected: %v", err)
	}
}

func TestMetricSchemaAndGoValidationParity(t *testing.T) {
	catalog := cloneMetricCatalog(t, validMetricCatalog(t))
	catalog.Metrics[0].SemanticType = "summary"
	goErr := catalog.Validate()
	schemaErr := validateDocument(t, compileSchema(t, "metric-catalog-v1.schema.json"), catalog)
	if (goErr == nil) != (schemaErr == nil) {
		t.Fatalf("Go validation = %v, JSON Schema validation = %v", goErr, schemaErr)
	}
}

func TestSLOSchemaRejectsInvalidHeader(t *testing.T) {
	catalog := validSLOCatalog()
	catalog.APIVersion = "inari.dev/v2"
	if err := validateDocument(t, compileSchema(t, "slo-catalog-v1.schema.json"), catalog); err == nil {
		t.Fatal("invalid apiVersion accepted")
	}
}
