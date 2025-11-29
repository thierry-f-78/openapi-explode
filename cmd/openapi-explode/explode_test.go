package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

func TestRun_InlineOnly(t *testing.T) {
	result, err := Run("testdata/inline_only.yaml", "json")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	if result.ExtractedCount != 3 {
		t.Errorf("expected 3 extracted schemas, got %d", result.ExtractedCount)
	}

	// Parser le JSON pour vérifier les schemas
	var doc openapi3.T
	if err := json.Unmarshal(result.Output, &doc); err != nil {
		t.Fatalf("failed to parse output: %v", err)
	}

	schemas := doc.Components.Schemas
	expected := []string{"CreateUserRequest", "CreateUserResponse200", "CreateUserResponse400"}
	for _, name := range expected {
		if _, ok := schemas[name]; !ok {
			t.Errorf("expected schema '%s' not found, got: %v", name, schemaNames(schemas))
		}
	}
}

func TestRun_InlineWithExistingSchemas(t *testing.T) {
	result, err := Run("testdata/inline_with_schemas.yaml", "json")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	// 3 nouveaux schemas extraits (UserAddress, GetUserResponse200, GetUserResponse200Metadata)
	if result.ExtractedCount != 3 {
		t.Errorf("expected 3 extracted schemas, got %d", result.ExtractedCount)
	}

	var doc openapi3.T
	if err := json.Unmarshal(result.Output, &doc); err != nil {
		t.Fatalf("failed to parse output: %v", err)
	}

	schemas := doc.Components.Schemas

	// Total: User (existant) + 3 extraits = 4
	if len(schemas) != 4 {
		t.Errorf("expected 4 schemas, got %d: %v", len(schemas), schemaNames(schemas))
	}

	expected := []string{"User", "UserAddress", "GetUserResponse200", "GetUserResponse200Metadata"}
	for _, name := range expected {
		if _, ok := schemas[name]; !ok {
			t.Errorf("expected schema '%s' not found, got: %v", name, schemaNames(schemas))
		}
	}
}

func TestRun_InvalidFile(t *testing.T) {
	_, err := Run("testdata/nonexistent.yaml", "json")
	if err == nil {
		t.Error("expected error for nonexistent file")
	}
}

func TestRun_YamlOutput(t *testing.T) {
	result, err := Run("testdata/inline_only.yaml", "yaml")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	// Vérifier que c'est du YAML valide (commence par "openapi:")
	if !strings.Contains(string(result.Output), "openapi:") {
		t.Error("expected YAML output to contain 'openapi:'")
	}

	// Vérifier que les schemas sont présents
	if !strings.Contains(string(result.Output), "CreateUserRequest") {
		t.Error("expected YAML output to contain 'CreateUserRequest'")
	}
}

func TestRun_InvalidFormat(t *testing.T) {
	_, err := Run("testdata/inline_only.yaml", "xml")
	if err == nil {
		t.Error("expected error for invalid format")
	}
}

func TestCheck_WithInlineSchemas(t *testing.T) {
	result, err := Check("testdata/inline_only.yaml")
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}

	if len(result.InlineSchemas) != 3 {
		t.Errorf("expected 3 inline schemas, got %d", len(result.InlineSchemas))
	}

	// Vérifier les noms suggérés
	names := make(map[string]bool)
	for _, s := range result.InlineSchemas {
		names[s.SuggestedName] = true
	}
	expected := []string{"CreateUserRequest", "CreateUserResponse200", "CreateUserResponse400"}
	for _, name := range expected {
		if !names[name] {
			t.Errorf("expected suggested name '%s' not found", name)
		}
	}
}

func TestCheck_NoInlineSchemas(t *testing.T) {
	result, err := Check("testdata/no_inline.yaml")
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}

	if len(result.InlineSchemas) != 0 {
		t.Errorf("expected 0 inline schemas, got %d", len(result.InlineSchemas))
	}
}

func TestCheck_WithExistingSchemas(t *testing.T) {
	result, err := Check("testdata/inline_with_schemas.yaml")
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}

	// UserAddress (dans User) + GetUserResponse200 + GetUserResponse200Metadata
	if len(result.InlineSchemas) != 3 {
		t.Errorf("expected 3 inline schemas, got %d: %v", len(result.InlineSchemas), result.InlineSchemas)
	}
}

func TestCheck_NestedInline(t *testing.T) {
	result, err := Check("testdata/nested_inline.yaml")
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}

	// Collecter les noms suggérés
	names := make(map[string]bool)
	for _, s := range result.InlineSchemas {
		names[s.SuggestedName] = true
	}

	// Vérifier chaque cas de récursion
	// Note: les arrays et objects sans properties ne sont pas extraits
	expected := []string{
		// Request body principal
		"TestNestedRequest",
		// Object in object (nested.deep)
		"TestNestedRequestNested",
		"TestNestedRequestNestedDeep",
		// Object in array (items[].item)
		"TestNestedRequestItemsItem",
		// Object in additionalProperties (metadata.additionalProperties)
		"TestNestedRequestMetadataValue",
		// Object in allOf
		"TestNestedResponse200",
		"TestNestedResponse200AllOf0",
		"TestNestedResponse200AllOf1",
		// Object in oneOf
		"TestNestedResponse201",
		"TestNestedResponse201OneOf0",
		"TestNestedResponse201OneOf1",
		// Object in anyOf
		"TestNestedResponse202",
		"TestNestedResponse202AnyOf0",
		"TestNestedResponse202AnyOf1",
	}

	for _, name := range expected {
		if !names[name] {
			t.Errorf("expected schema '%s' not found in: %v", name, getKeys(names))
		}
	}

	// Vérifier le nombre total
	if len(result.InlineSchemas) != len(expected) {
		t.Errorf("expected %d inline schemas, got %d", len(expected), len(result.InlineSchemas))
	}
}

func TestRun_NestedInline(t *testing.T) {
	result, err := Run("testdata/nested_inline.yaml", "json")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	var doc openapi3.T
	if err := json.Unmarshal(result.Output, &doc); err != nil {
		t.Fatalf("failed to parse output: %v", err)
	}

	schemas := doc.Components.Schemas

	// Vérifier que tous les schemas imbriqués ont été extraits
	expected := []string{
		"TestNestedRequest",
		"TestNestedRequestNested",
		"TestNestedRequestNestedDeep",
		"TestNestedRequestItemsItem",
		"TestNestedRequestMetadataValue",
		"TestNestedResponse200",
		"TestNestedResponse200AllOf0",
		"TestNestedResponse200AllOf1",
		"TestNestedResponse201",
		"TestNestedResponse201OneOf0",
		"TestNestedResponse201OneOf1",
		"TestNestedResponse202",
		"TestNestedResponse202AnyOf0",
		"TestNestedResponse202AnyOf1",
	}

	for _, name := range expected {
		if _, ok := schemas[name]; !ok {
			t.Errorf("expected schema '%s' not found in components/schemas: %v", name, schemaNames(schemas))
		}
	}

	// Vérifier que les références sont correctes
	// Request body doit référencer TestNestedRequest
	reqSchema := doc.Paths.Find("/test").Post.RequestBody.Value.Content["application/json"].Schema
	if reqSchema.Ref != "#/components/schemas/TestNestedRequest" {
		t.Errorf("request body should reference TestNestedRequest, got %s", reqSchema.Ref)
	}

	// TestNestedRequest.nested doit référencer TestNestedRequestNested
	nestedProp := schemas["TestNestedRequest"].Value.Properties["nested"]
	if nestedProp.Ref != "#/components/schemas/TestNestedRequestNested" {
		t.Errorf("nested property should reference TestNestedRequestNested, got %s", nestedProp.Ref)
	}

	// TestNestedRequestNested.deep doit référencer TestNestedRequestNestedDeep
	deepProp := schemas["TestNestedRequestNested"].Value.Properties["deep"]
	if deepProp.Ref != "#/components/schemas/TestNestedRequestNestedDeep" {
		t.Errorf("deep property should reference TestNestedRequestNestedDeep, got %s", deepProp.Ref)
	}

	// TestNestedResponse200.allOf[0] doit référencer TestNestedResponse200AllOf0
	allOf0 := schemas["TestNestedResponse200"].Value.AllOf[0]
	if allOf0.Ref != "#/components/schemas/TestNestedResponse200AllOf0" {
		t.Errorf("allOf[0] should reference TestNestedResponse200AllOf0, got %s", allOf0.Ref)
	}
}

func getKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

func schemaNames(schemas openapi3.Schemas) []string {
	names := make([]string, 0, len(schemas))
	for name := range schemas {
		names = append(names, name)
	}
	return names
}
