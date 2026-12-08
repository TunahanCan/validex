package httpexec

import (
	"context"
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

func TestBuildRequestDeduplicatesSingletonContentTypeHeader(t *testing.T) {
	t.Parallel()
	req, _, err := buildRequest(
		context.Background(),
		Request{
			Method: "POST",
			URL:    "http://127.0.0.1:8081/orders",
			Headers: []HeaderField{
				{Name: "Content-Type", Value: "application/json"},
				{Name: "content-type", Value: "application/json"},
				{Name: "Authorization", Value: "Bearer old"},
				{Name: "authorization", Value: "Bearer fresh"},
				{Name: "X-Api-Key", Value: "abc"},
				{Name: "x-api-key", Value: "abc"},
				{Name: "X-Tag", Value: "a"},
				{Name: "X-Tag", Value: "b"},
			},
			Body: []byte(`{"ok":true}`),
		},
		Options{},
	)
	if err != nil {
		t.Fatalf("buildRequest failed: %v", err)
	}
	if got := req.Header.Values("Content-Type"); len(got) != 1 || got[0] != "application/json" {
		t.Fatalf("expected single Content-Type header, got %#v", got)
	}
	if got := req.Header.Values("Authorization"); len(got) != 1 || got[0] != "Bearer fresh" {
		t.Fatalf("expected last Authorization header to win, got %#v", got)
	}
	if got := req.Header.Values("X-Api-Key"); len(got) != 1 || got[0] != "abc" {
		t.Fatalf("expected exact duplicate X-Api-Key deduplicated, got %#v", got)
	}
	if got := req.Header.Values("X-Tag"); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("expected distinct multi-value X-Tag preserved, got %#v", got)
	}
}
