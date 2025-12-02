# openapi-explode

Extracts inline object schemas from OpenAPI 3.x specifications into named
`components/schemas`, making code generation with [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen)
cleaner and types more reusable.

## The Problem

When using [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen) to
generate Go code from an OpenAPI spec, nested inline object definitions result
in anonymous structs. These anonymous structs cannot be exported or reused in
other parts of your codebase.

For example, this OpenAPI definition with a nested `address` object:

```yaml
paths:
  /users:
    post:
      operationId: createUser
      requestBody:
        content:
          application/json:
            schema:
              type: object
              properties:
                name:
                  type: string
                address:       # <- inline object
                  type: object
                  properties:
                    street:
                      type: string
                    city:
                      type: string
```

Generates this Go code with an anonymous struct:

```go
type CreateUserJSONBody struct {
    Address *struct {  // <- anonymous struct, cannot be exported
        City   *string `json:"city,omitempty"`
        Street *string `json:"street,omitempty"`
    } `json:"address,omitempty"`
    Name *string `json:"name,omitempty"`
}
```

The `Address` field is an anonymous struct that cannot be referenced or reused elsewhere in your code.

## The Solution

Run `openapi-explode` on your OpenAPI spec **before** generating code with
oapi-codegen:

```bash
openapi-explode -i api.yaml -o api-exploded.yaml -f yaml
oapi-codegen -generate types -o types.gen.go api-exploded.yaml
```

Now oapi-codegen generates proper named types:

```go
type CreateUserRequest struct {
    Address *CreateUserRequestAddress `json:"address,omitempty"`
    Name    *string                   `json:"name,omitempty"`
}

type CreateUserRequestAddress struct {
    City   *string `json:"city,omitempty"`
    Street *string `json:"street,omitempty"`
}
```

`CreateUserRequestAddress` is now a named type that can be exported and reused.

## Installation

```bash
go install github.com/thierry-f-78/openapi-explode/cmd/openapi-explode@latest
```

## Usage

```bash
# Read from stdin, output to stdout (JSON)
cat api.yaml | openapi-explode

# Read from file, output to stdout (YAML)
openapi-explode -i api.yaml -f yaml

# Read from stdin, output to file
cat api.yaml | openapi-explode -o api-exploded.json

# Read from file, output to file
openapi-explode -i api.yaml -o api-exploded.yaml -f yaml

# Check mode for CI (exit 1 if inline schemas found)
openapi-explode -c -i api.yaml
```

## Options

| Short | Long | Description |
|-------|------|-------------|
| `-i` | `-input` | Input file (default: stdin, use `-` for stdin) |
| `-o` | `-output` | Output file (default: stdout, use `-` for stdout) |
| `-f` | `-format` | Output format: `json` or `yaml` (default: `json`) |
| `-c` | `-check` | Check for inline schemas (exit 1 if found) |

## License

Apache License 2.0 - see [LICENSE](LICENSE) for details.
