package httpexec

import (
	"encoding/json"
	"strings"
)

// AppendDefaultJSONContentType adds the JSON media type for a non-empty,
// valid JSON body when the caller has not declared Content-Type. Callers use
// contentTypeDeclared to preserve explicit opt-outs such as disabled editor
// rows, which are intentionally absent from headers at execution time.
func AppendDefaultJSONContentType(
	headers []HeaderField,
	body []byte,
	contentTypeDeclared bool,
) []HeaderField {
	if contentTypeDeclared || len(body) == 0 || !json.Valid(body) {
		return headers
	}
	for _, header := range headers {
		if strings.EqualFold(header.Name, "Content-Type") {
			return headers
		}
	}
	return append(headers, HeaderField{
		Name:  "Content-Type",
		Value: "application/json",
	})
}
