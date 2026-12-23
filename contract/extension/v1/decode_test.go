package extensionv1_test

import (
	"errors"
	"strings"
	"testing"

	extensionv1 "github.com/7K-Inari/inari-api/contract/extension/v1"
)

func TestDecodeSpecValidFullManifestAndAdditiveFields(t *testing.T) {
	doc := []byte(`apiVersion: inari.io/v1alpha1
kind: Extension
spec:
  kinds: [backend, ui]
  contracts:
    backend: [inari.plugin.v1, inari.plugin.v2]
    ui:
      sdk: ">=0.1.8 <2.0.0"
      hostApi: inari.ui.v1
    futureOptional: preserved-by-forward-compatible-readers
  auth:
    methods: []
`)
	contracts, err := extensionv1.DecodeSpec(doc)
	if err != nil {
		t.Fatalf("DecodeSpec valid document: %v", err)
	}
	if contracts == nil || len(contracts.Backend) != 2 || contracts.Backend[1] != "inari.plugin.v2" {
		t.Fatalf("backend = %#v", contracts)
	}
	if contracts.UI == nil || contracts.UI.HostAPI != extensionv1.UIHostAPIV1 || contracts.UI.SDK != ">=0.1.8 <2.0.0" {
		t.Fatalf("ui = %#v", contracts.UI)
	}
	if err := extensionv1.ValidateDeclaration(contracts, true, true); err != nil {
		t.Fatalf("valid full document rejected: %v", err)
	}
}

func TestDecodeSpecRESTSpecAndMissing(t *testing.T) {
	contracts, err := extensionv1.DecodeSpec([]byte(`{"contracts":{"backend":["inari.plugin.v1"]}}`))
	if err != nil || contracts == nil || len(contracts.Backend) != 1 {
		t.Fatalf("REST spec decode = %#v, %v", contracts, err)
	}
	contracts, err = extensionv1.DecodeSpec([]byte(`{"auth":{"methods":[]}}`))
	if err != nil || contracts != nil {
		t.Fatalf("missing contracts = %#v, %v; want nil, nil", contracts, err)
	}
}

func TestDecodeSpecRejectsMalformedDocuments(t *testing.T) {
	tests := []struct {
		name string
		doc  string
		want string
	}{
		{"empty", "", "empty"},
		{"multiple documents", "spec: {}\n---\nspec: {}\n", "multiple"},
		{"duplicate keys", "spec:\n  contracts:\n    backend: [inari.plugin.v1]\n    backend: [inari.plugin.v1]\n", "duplicate"},
		{"null contracts", "spec:\n  contracts: null\n", "mapping"},
		{"non-mapping document", "[]", "one mapping"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := extensionv1.DecodeSpec([]byte(tc.doc))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestDecodeSpecRequestedPresencePrecedesSemanticValidation(t *testing.T) {
	for _, tc := range []struct {
		name    string
		doc     string
		backend bool
		ui      bool
		path    string
	}{
		{name: "missing backend with malformed UI", doc: `{"contracts":{"ui":{"sdk":"bad","hostApi":"inari.ui.v1"}}}`, backend: true, path: "spec.contracts.backend"},
		{name: "missing UI with malformed backend", doc: `{"contracts":{"backend":["not-a-contract"]}}`, ui: true, path: "spec.contracts.ui"},
		{name: "empty object backend", doc: `{"contracts":{}}`, backend: true, path: "spec.contracts.backend"},
		{name: "empty object UI", doc: `{"contracts":{}}`, ui: true, path: "spec.contracts.ui"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			contracts, err := extensionv1.DecodeSpec([]byte(tc.doc))
			if err == nil {
				err = extensionv1.ValidateDeclaration(contracts, tc.backend, tc.ui)
			}
			var contractErr *extensionv1.ContractError
			if !errors.As(err, &contractErr) || contractErr.Code != extensionv1.CodeContractRequired || contractErr.Path != tc.path {
				t.Fatalf("error = %#v, want contract_required at %s", err, tc.path)
			}
		})
	}
}

func TestDecodeSpecThenValidateDeclarationRejectsMalformedShapes(t *testing.T) {
	for _, tc := range []struct {
		name    string
		doc     string
		backend bool
		ui      bool
		path    string
	}{
		{name: "empty backend", doc: `{"contracts":{"backend":[]}}`, backend: true, path: "spec.contracts.backend"},
		{name: "duplicate backend", doc: `{"contracts":{"backend":["inari.plugin.v1","inari.plugin.v1"]}}`, backend: true, path: "spec.contracts.backend"},
		{name: "empty UI", doc: `{"contracts":{"ui":{}}}`, ui: true, path: "spec.contracts.ui.hostApi"},
		{name: "invalid SDK", doc: `{"contracts":{"backend":["inari.plugin.v1"],"ui":{"sdk":"bad","hostApi":"inari.ui.v1"}}}`, backend: true, path: "spec.contracts.ui.sdk"},
		{name: "invalid backend", doc: `{"contracts":{"backend":["bad"],"ui":{"sdk":"^0.1.8","hostApi":"inari.ui.v1"}}}`, ui: true, path: "spec.contracts.backend"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			contracts, err := extensionv1.DecodeSpec([]byte(tc.doc))
			if err == nil {
				err = extensionv1.ValidateDeclaration(contracts, tc.backend, tc.ui)
			}
			var contractErr *extensionv1.ContractError
			if !errors.As(err, &contractErr) || contractErr.Code != extensionv1.CodeContractMalformed || contractErr.Path != tc.path {
				t.Fatalf("error = %#v, want contract_malformed at %s", err, tc.path)
			}
		})
	}
}

func TestDecodeSpecStructuralTypeErrorsRemainMalformed(t *testing.T) {
	for _, doc := range []string{
		`{"contracts":{"ui":"not-an-object"}}`,
		`{"spec":{"contracts":{"ui":[]}}}`,
		`{"contracts":{"backend":"inari.plugin.v1"}}`,
	} {
		_, err := extensionv1.DecodeSpec([]byte(doc))
		var contractErr *extensionv1.ContractError
		if !errors.As(err, &contractErr) || contractErr.Code != extensionv1.CodeContractMalformed || contractErr.Path != "spec.contracts" {
			t.Fatalf("document %s: error = %#v, want contract_malformed at spec.contracts", doc, err)
		}
	}
}

func TestDecodeSpecErrorIsTyped(t *testing.T) {
	_, err := extensionv1.DecodeSpec([]byte("spec:\n  contracts: null\n"))
	var contractErr *extensionv1.ContractError
	if !errors.As(err, &contractErr) || contractErr.Code != extensionv1.CodeContractMalformed {
		t.Fatalf("error = %#v, want contract_malformed", err)
	}
}
