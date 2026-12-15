package src

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSchemaErrorsAreMaskedAndPointAtTheViolation(t *testing.T) {
	for _, tc := range []struct {
		name, config, pointer, message string
	}{
		{
			name:    "not",
			config:  `{"platform": {"use": "secret ${env:value}"}, "ecosystems": [{"use": "a"}]}`,
			pointer: "/platform/use",
			message: "value matches a shape it must not",
		},
		{
			name:    "type",
			config:  `{"platform": {"use": "a", "with": "secret value"}, "ecosystems": [{"use": "a"}]}`,
			pointer: "/platform/with",
			message: "value must be of type object",
		},
		{
			name:    "additional property",
			config:  `{"platform": {"use": "a"}, "ecosystems": [{"use": "a"}], "nope": "secret value"}`,
			pointer: "/nope",
			message: `additional properties 'nope' not allowed`,
		},
		{
			name:    "required",
			config:  `{"ecosystems": [{"use": "a"}]}`,
			message: `missing property 'platform'`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateSchema(repoKind.schema, jsonValue(t, tc.config))
			var schemaErr *SchemaError
			require.ErrorAs(t, err, &schemaErr)
			assert.Equal(t, tc.pointer, schemaErr.Pointer)
			if tc.message != "" {
				assert.Equal(t, tc.message, schemaErr.Message)
			}
			assert.NotContains(t, err.Error(), "secret value")
		})
	}
}

func TestSchemaErrorsReportABadKeyAtTheKey(t *testing.T) {
	for _, tc := range []struct {
		name, config, pointer string
		kind                  *fileKind
	}{
		// After the platform, the ecosystems are validated, which used to overwrite the location of /platform/with.
		{"nested", `{"platform": {"use": "a", "with": {"Bad": 1}}, "ecosystems": [{"use": "b"}]}`, "/platform/with/Bad", repoKind},
		{"top level", `{"secrets": {"Bad": {"value": "x", "hosts": ["a.com"]}}, "repos": [{"origin": "https://a/b.git"}]}`, "/secrets/Bad", botKind},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateSchema(tc.kind.schema, jsonValue(t, tc.config))
			var schemaErr *SchemaError
			require.ErrorAs(t, err, &schemaErr)
			assert.Equal(t, tc.pointer, schemaErr.Pointer)
			assert.Equal(t, "key does not match the pattern ^[a-z][a-z0-9_]*$", schemaErr.Message)
		})
	}
}
