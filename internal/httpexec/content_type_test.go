package httpexec

import (
	"strings"
	"testing"
)

func TestAppendDefaultJSONContentType(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name                 string
		body                 string
		headers              []HeaderField
		contentTypeDeclared  bool
		wantContentType      string
		wantContentTypeCount int
	}{
		{
			name:                 "object",
			body:                 `{"ready":true}`,
			wantContentType:      "application/json",
			wantContentTypeCount: 1,
		},
		{
			name:                 "array with surrounding whitespace",
			body:                 " \n [1, 2, 3] \t",
			wantContentType:      "application/json",
			wantContentTypeCount: 1,
		},
		{
			name:                 "scalar",
			body:                 "true",
			wantContentType:      "application/json",
			wantContentTypeCount: 1,
		},
		{name: "empty body"},
		{name: "whitespace body", body: " \n\t "},
		{name: "invalid JSON", body: `{"ready":`},
		{
			name: "explicit mixed case header",
			body: `{"ready":true}`,
			headers: []HeaderField{
				{Name: "cOnTeNt-TyPe", Value: "application/problem+json"},
			},
			wantContentType:      "application/problem+json",
			wantContentTypeCount: 1,
		},
		{
			name:                 "disabled declaration suppresses default",
			body:                 `{"ready":true}`,
			contentTypeDeclared:  true,
			wantContentTypeCount: 0,
		},
	}

	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got := AppendDefaultJSONContentType(
				append([]HeaderField(nil), test.headers...),
				[]byte(test.body),
				test.contentTypeDeclared,
			)
			contentTypes := make([]string, 0, 1)
			for _, header := range got {
				if strings.EqualFold(header.Name, "Content-Type") {
					contentTypes = append(contentTypes, header.Value)
				}
			}
			if len(contentTypes) != test.wantContentTypeCount {
				t.Fatalf(
					"Content-Type values = %#v, want count %d",
					contentTypes,
					test.wantContentTypeCount,
				)
			}
			if test.wantContentTypeCount > 0 &&
				contentTypes[0] != test.wantContentType {
				t.Fatalf(
					"Content-Type = %q, want %q",
					contentTypes[0],
					test.wantContentType,
				)
			}
		})
	}
}
