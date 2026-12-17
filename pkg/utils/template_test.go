package utils_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ft-t/apimonkey/pkg/utils"
)

func TestExecuteTemplate(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		params   any
		expected string
	}{
		{name: "empty input", input: "", params: nil, expected: ""},
		{name: "plain text", input: "status", params: nil, expected: "status"},
		{
			name:     "map parameters",
			input:    "https://example.test/{{.Project}}",
			params:   map[string]string{"Project": "api-monkey"},
			expected: "https://example.test/api-monkey",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := utils.ExecuteTemplate(test.input, test.params)

			require.NoError(t, err)
			assert.Equal(t, test.expected, result)
		})
	}
}

func TestExecuteTemplateFailure(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		params any
		err    string
	}{
		{name: "parse error", input: "{{", params: nil, err: "can not parse template"},
		{
			name:   "execute error",
			input:  "{{.Missing.Field}}",
			params: struct{}{},
			err:    "can not execute template",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := utils.ExecuteTemplate(test.input, test.params)

			assert.Empty(t, result)
			require.ErrorContains(t, err, test.err)
		})
	}
}
