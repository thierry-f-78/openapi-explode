package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"gopkg.in/yaml.v3"
)

// loadDocument loads an OpenAPI document from a file or stdin (if path is empty or "-")
func loadDocument(path string) (*openapi3.T, error) {
	var doc *openapi3.T
	var err error

	if path == "" || path == "-" {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return nil, fmt.Errorf("reading stdin: %w", err)
		}
		doc, err = openapi3.NewLoader().LoadFromData(data)
		if err != nil {
			return nil, fmt.Errorf("parsing stdin: %w", err)
		}
	} else {
		doc, err = openapi3.NewLoader().LoadFromFile(path)
		if err != nil {
			return nil, fmt.Errorf("loading file: %w", err)
		}
	}

	if !strings.HasPrefix(doc.OpenAPI, "3.") {
		return nil, fmt.Errorf("only OpenAPI 3.x supported, got %s", doc.OpenAPI)
	}

	return doc, nil
}

// Flattener extracts inline schemas to components/schemas
type Flattener struct {
	schemas openapi3.Schemas // pointer to components/schemas
}

// toPascalCase converts a string to PascalCase
func toPascalCase(s string) string {
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return r == '_' || r == '-' || r == ' ' || r == '/' || r == '{' || r == '}'
	})
	var b strings.Builder
	for _, p := range parts {
		if len(p) > 0 {
			b.WriteString(strings.ToUpper(p[:1]))
			b.WriteString(p[1:])
		}
	}
	return b.String()
}

// generateName generates a unique name for a schema
func (f *Flattener) generateName(base string) string {
	name := toPascalCase(base)
	if name == "" {
		name = "InlineSchema"
	}
	if _, exists := f.schemas[name]; !exists {
		return name
	}
	for i := 1; ; i++ {
		candidate := fmt.Sprintf("%s%d", name, i)
		if _, exists := f.schemas[candidate]; !exists {
			return candidate
		}
	}
}

// isInlineObject checks if the schema is an inline object to extract
func isInlineObject(ref *openapi3.SchemaRef) bool {
	if ref == nil || ref.Ref != "" || ref.Value == nil {
		return false
	}
	s := ref.Value
	// Object with properties
	if s.Type != nil && s.Type.Is("object") && len(s.Properties) > 0 {
		return true
	}
	// Composition (allOf/oneOf/anyOf)
	if len(s.AllOf) > 0 || len(s.OneOf) > 0 || len(s.AnyOf) > 0 {
		return true
	}
	return false
}

// processSchema recursively traverses a schema and extracts inline objects
func (f *Flattener) processSchema(ref *openapi3.SchemaRef, inheritedName string) *openapi3.SchemaRef {
	if ref == nil || ref.Ref != "" || ref.Value == nil {
		return ref
	}

	s := ref.Value

	// If it's an inline object -> extract it
	if isInlineObject(ref) {
		name := f.generateName(inheritedName)
		// First recursively process its children
		f.processSchemaChildren(s, name)
		// Then add it to schemas
		f.schemas[name] = ref
		// Return a reference
		return &openapi3.SchemaRef{Ref: "#/components/schemas/" + name}
	}

	// Otherwise, process its children
	f.processSchemaChildren(s, inheritedName)
	return ref
}

// processSchemaChildren traverses the children of a schema
func (f *Flattener) processSchemaChildren(s *openapi3.Schema, baseName string) {
	// Object properties
	for propName, propRef := range s.Properties {
		s.Properties[propName] = f.processSchema(propRef, baseName+toPascalCase(propName))
	}

	// Array items
	if s.Items != nil {
		s.Items = f.processSchema(s.Items, baseName+"Item")
	}

	// AdditionalProperties (map)
	if s.AdditionalProperties.Schema != nil {
		s.AdditionalProperties.Schema = f.processSchema(s.AdditionalProperties.Schema, baseName+"Value")
	}

	// Composition
	for i, sub := range s.AllOf {
		s.AllOf[i] = f.processSchema(sub, fmt.Sprintf("%sAllOf%d", baseName, i))
	}
	for i, sub := range s.OneOf {
		s.OneOf[i] = f.processSchema(sub, fmt.Sprintf("%sOneOf%d", baseName, i))
	}
	for i, sub := range s.AnyOf {
		s.AnyOf[i] = f.processSchema(sub, fmt.Sprintf("%sAnyOf%d", baseName, i))
	}
	if s.Not != nil {
		s.Not = f.processSchema(s.Not, baseName+"Not")
	}
}

// Flatten traverses the document and extracts all inline schemas
func (f *Flattener) Flatten(doc *openapi3.T) {
	// Ensure components/schemas exists
	if doc.Components == nil {
		doc.Components = &openapi3.Components{}
	}
	if doc.Components.Schemas == nil {
		doc.Components.Schemas = make(openapi3.Schemas)
	}
	f.schemas = doc.Components.Schemas

	// Traverse paths/methods
	for path, pathItem := range doc.Paths.Map() {
		if pathItem == nil {
			continue
		}
		basePath := toPascalCase(path)

		for method, op := range pathItem.Operations() {
			baseName := basePath + toPascalCase(strings.ToLower(method))
			if op.OperationID != "" {
				baseName = toPascalCase(op.OperationID)
			}

			// Request body
			if op.RequestBody != nil && op.RequestBody.Value != nil {
				for _, mt := range op.RequestBody.Value.Content {
					if mt != nil && mt.Schema != nil {
						mt.Schema = f.processSchema(mt.Schema, baseName+"Request")
					}
				}
			}

			// Responses
			if op.Responses != nil {
				for code, respRef := range op.Responses.Map() {
					if respRef == nil || respRef.Value == nil {
						continue
					}
					respName := baseName + "Response" + code
					for _, mt := range respRef.Value.Content {
						if mt != nil && mt.Schema != nil {
							mt.Schema = f.processSchema(mt.Schema, respName)
						}
					}
				}
			}

			// Parameters
			for _, paramRef := range op.Parameters {
				if paramRef != nil && paramRef.Value != nil && paramRef.Value.Schema != nil {
					paramRef.Value.Schema = f.processSchema(paramRef.Value.Schema, baseName+"Param"+toPascalCase(paramRef.Value.Name))
				}
			}
		}
	}

	// Traverse existing schemas in components/schemas
	for name, schemaRef := range f.schemas {
		f.processSchemaChildren(schemaRef.Value, name)
	}
}

// InlineSchema represents a detected inline schema
type InlineSchema struct {
	Location      string // e.g., "POST /users → requestBody"
	SuggestedName string // e.g., "CreateUserRequest"
}

// CheckResult contains the check result
type CheckResult struct {
	InlineSchemas []InlineSchema
}

// Check traverses the document and returns detected inline schemas (without modifying the document)
func Check(inputFile string) (*CheckResult, error) {
	doc, err := loadDocument(inputFile)
	if err != nil {
		return nil, err
	}

	var inlines []InlineSchema
	existingSchemas := make(map[string]bool)
	if doc.Components != nil {
		for name := range doc.Components.Schemas {
			existingSchemas[name] = true
		}
	}

	// Function to generate a unique name
	usedNames := make(map[string]bool)
	for name := range existingSchemas {
		usedNames[name] = true
	}
	generateName := func(base string) string {
		name := toPascalCase(base)
		if name == "" {
			name = "InlineSchema"
		}
		if !usedNames[name] {
			usedNames[name] = true
			return name
		}
		for i := 1; ; i++ {
			candidate := fmt.Sprintf("%s%d", name, i)
			if !usedNames[candidate] {
				usedNames[candidate] = true
				return candidate
			}
		}
	}

	// Recursive function to detect inline schemas
	var checkSchema func(ref *openapi3.SchemaRef, baseName, location string)
	var checkSchemaChildren func(s *openapi3.Schema, baseName, location string)

	checkSchema = func(ref *openapi3.SchemaRef, baseName, location string) {
		if ref == nil || ref.Ref != "" || ref.Value == nil {
			return
		}
		if isInlineObject(ref) {
			name := generateName(baseName)
			inlines = append(inlines, InlineSchema{
				Location:      location,
				SuggestedName: name,
			})
			checkSchemaChildren(ref.Value, name, location)
		} else {
			checkSchemaChildren(ref.Value, baseName, location)
		}
	}

	checkSchemaChildren = func(s *openapi3.Schema, baseName, location string) {
		for propName, propRef := range s.Properties {
			checkSchema(propRef, baseName+toPascalCase(propName), location+"."+propName)
		}
		if s.Items != nil {
			checkSchema(s.Items, baseName+"Item", location+".items")
		}
		if s.AdditionalProperties.Schema != nil {
			checkSchema(s.AdditionalProperties.Schema, baseName+"Value", location+".additionalProperties")
		}
		for i, sub := range s.AllOf {
			checkSchema(sub, fmt.Sprintf("%sAllOf%d", baseName, i), fmt.Sprintf("%s.allOf[%d]", location, i))
		}
		for i, sub := range s.OneOf {
			checkSchema(sub, fmt.Sprintf("%sOneOf%d", baseName, i), fmt.Sprintf("%s.oneOf[%d]", location, i))
		}
		for i, sub := range s.AnyOf {
			checkSchema(sub, fmt.Sprintf("%sAnyOf%d", baseName, i), fmt.Sprintf("%s.anyOf[%d]", location, i))
		}
		if s.Not != nil {
			checkSchema(s.Not, baseName+"Not", location+".not")
		}
	}

	// Traverse paths/methods
	for path, pathItem := range doc.Paths.Map() {
		if pathItem == nil {
			continue
		}
		basePath := toPascalCase(path)

		for method, op := range pathItem.Operations() {
			baseName := basePath + toPascalCase(strings.ToLower(method))
			if op.OperationID != "" {
				baseName = toPascalCase(op.OperationID)
			}
			opLocation := fmt.Sprintf("%s %s", method, path)

			// Request body
			if op.RequestBody != nil && op.RequestBody.Value != nil {
				for contentType, mt := range op.RequestBody.Value.Content {
					if mt != nil && mt.Schema != nil {
						checkSchema(mt.Schema, baseName+"Request", fmt.Sprintf("%s → requestBody[%s]", opLocation, contentType))
					}
				}
			}

			// Responses
			if op.Responses != nil {
				for code, respRef := range op.Responses.Map() {
					if respRef == nil || respRef.Value == nil {
						continue
					}
					respName := baseName + "Response" + code
					for contentType, mt := range respRef.Value.Content {
						if mt != nil && mt.Schema != nil {
							checkSchema(mt.Schema, respName, fmt.Sprintf("%s → response[%s][%s]", opLocation, code, contentType))
						}
					}
				}
			}

			// Parameters
			for _, paramRef := range op.Parameters {
				if paramRef != nil && paramRef.Value != nil && paramRef.Value.Schema != nil {
					checkSchema(paramRef.Value.Schema, baseName+"Param"+toPascalCase(paramRef.Value.Name),
						fmt.Sprintf("%s → param[%s]", opLocation, paramRef.Value.Name))
				}
			}
		}
	}

	// Traverse existing schemas
	if doc.Components != nil {
		for name, schemaRef := range doc.Components.Schemas {
			if schemaRef != nil && schemaRef.Value != nil {
				checkSchemaChildren(schemaRef.Value, name, fmt.Sprintf("components/schemas/%s", name))
			}
		}
	}

	return &CheckResult{InlineSchemas: inlines}, nil
}

// Result contains the flattening result
type Result struct {
	Output         []byte
	ExtractedCount int
}

// Run loads an OpenAPI file, extracts inline schemas, and returns the result
// format: "json" or "yaml"
func Run(inputFile, format string) (*Result, error) {
	doc, err := loadDocument(inputFile)
	if err != nil {
		return nil, err
	}

	initialCount := 0
	if doc.Components != nil {
		initialCount = len(doc.Components.Schemas)
	}

	f := &Flattener{}
	f.Flatten(doc)

	var output []byte
	switch format {
	case "yaml":
		output, err = yaml.Marshal(doc)
	case "json":
		output, err = json.MarshalIndent(doc, "", "  ")
	default:
		return nil, fmt.Errorf("unsupported format: %s (use 'json' or 'yaml')", format)
	}
	if err != nil {
		return nil, fmt.Errorf("marshaling output: %w", err)
	}

	return &Result{
		Output:         output,
		ExtractedCount: len(f.schemas) - initialCount,
	}, nil
}

func main() {
	var inputFile, outputFile, format string
	var check bool
	flag.StringVar(&inputFile, "input", "", "Input file (default: stdin)")
	flag.StringVar(&inputFile, "i", "", "Input file (shorthand)")
	flag.StringVar(&outputFile, "output", "", "Output file (default: stdout)")
	flag.StringVar(&outputFile, "o", "", "Output file (shorthand)")
	flag.StringVar(&format, "format", "json", "Output format: json or yaml")
	flag.StringVar(&format, "f", "json", "Output format (shorthand)")
	flag.BoolVar(&check, "check", false, "Check for inline schemas (exit 1 if found)")
	flag.BoolVar(&check, "c", false, "Check for inline schemas (shorthand)")
	flag.Parse()

	// Check mode
	if check {
		result, err := Check(inputFile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		if len(result.InlineSchemas) > 0 {
			fmt.Fprintf(os.Stderr, "Found %d inline schema(s) to extract:\n", len(result.InlineSchemas))
			for _, s := range result.InlineSchemas {
				fmt.Fprintf(os.Stderr, "  - %s → %s\n", s.Location, s.SuggestedName)
			}
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, "No inline schemas found.")
		os.Exit(0)
	}

	// Transform mode
	result, err := Run(inputFile, format)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	// Output to file or stdout
	if outputFile != "" && outputFile != "-" {
		if err := os.WriteFile(outputFile, result.Output, 0644); err != nil {
			fmt.Fprintf(os.Stderr, "Error writing file: %v\n", err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "Extracted %d new schemas\n", result.ExtractedCount)
	} else {
		fmt.Print(string(result.Output))
	}
}
