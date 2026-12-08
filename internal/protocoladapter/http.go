package protocoladapter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"validex/internal/httpexec"
)

const (
	defaultHTTPTimeoutMS = 600_000
	maximumHTTPTimeoutMS = 86_400_000
)

// HTTPHeader is one ordered request header. Disabled rows can survive plan
// editing without being sent over the wire.
type HTTPHeader struct {
	Enabled bool   `json:"enabled"`
	Name    string `json:"name"`
	Value   string `json:"value"`
}

// HTTPConfiguration is the strict JSON payload accepted by HTTPAdapter.
type HTTPConfiguration struct {
	Method             string       `json:"method"`
	URL                string       `json:"url"`
	Headers            []HTTPHeader `json:"headers,omitempty"`
	Body               string       `json:"body,omitempty"`
	TimeoutMS          int          `json:"timeoutMs,omitempty"`
	InsecureSkipVerify bool         `json:"insecureSkipVerify,omitempty"`
}

// HTTPAdapter exposes the existing bounded HTTP executor through the protocol
// adapter boundary. A nil executor creates an owned executor.
type HTTPAdapter struct {
	executor *httpexec.Executor
	owned    bool
}

// NewHTTPAdapter constructs the built-in HTTP adapter.
func NewHTTPAdapter(executor *httpexec.Executor) *HTTPAdapter {
	if executor != nil {
		return &HTTPAdapter{executor: executor}
	}
	return &HTTPAdapter{
		executor: httpexec.NewExecutor(httpexec.ExecutorConfig{}),
		owned:    true,
	}
}

// Close releases connections only when the adapter created its executor.
func (adapter *HTTPAdapter) Close() {
	if adapter != nil && adapter.owned && adapter.executor != nil {
		adapter.executor.CloseIdleConnections()
	}
}

// Descriptor returns safe discovery metadata for the built-in HTTP adapter.
func (adapter *HTTPAdapter) Descriptor() Descriptor {
	return cloneDescriptor(Descriptor{
		ID:          "validex.http",
		APIVersion:  CurrentAPIVersion,
		Protocol:    ProtocolHTTP,
		DisplayName: "HTTP",
		Capabilities: []Capability{
			CapabilityRequestResponse,
			CapabilityCustomHeaders,
			CapabilityRequestBody,
			CapabilityTLS,
		},
		Security: SecurityMetadata{
			NetworkSchemes:        []string{"http", "https"},
			RequiredPermissions:   []Permission{PermissionNetwork},
			OptionalPermissions:   []Permission{PermissionInsecureTLS, PermissionSecretMaterial},
			AcceptsSecretMaterial: true,
		},
	})
}

// Execute decodes one HTTP request, checks explicit permissions, and delegates
// transport policy and response bounds to httpexec.
func (adapter *HTTPAdapter) Execute(
	ctx context.Context,
	invocation Invocation,
	_ EventSink,
) (Result, error) {
	var result Result
	if adapter == nil || adapter.executor == nil {
		return result, fmt.Errorf("HTTP protocol adapter is not initialized")
	}
	descriptor := adapter.Descriptor()
	if err := validateInvocation(invocation, descriptor); err != nil {
		return result, err
	}
	configuration, err := decodeHTTPConfiguration(invocation.Configuration)
	if err != nil {
		return result, err
	}
	if configuration.InsecureSkipVerify &&
		!hasGrantedPermission(invocation, PermissionInsecureTLS) {
		return result, fmt.Errorf(
			"HTTP protocol adapter requires permission %q when insecureSkipVerify is enabled",
			PermissionInsecureTLS,
		)
	}
	if containsSensitiveHTTPHeader(configuration.Headers) &&
		!hasGrantedPermission(invocation, PermissionSecretMaterial) {
		return result, fmt.Errorf(
			"HTTP protocol adapter requires permission %q for sensitive headers",
			PermissionSecretMaterial,
		)
	}

	timeoutMS := configuration.TimeoutMS
	if timeoutMS == 0 {
		timeoutMS = defaultHTTPTimeoutMS
	}
	if timeoutMS < 1 || timeoutMS > maximumHTTPTimeoutMS {
		return result, fmt.Errorf(
			"HTTP protocol adapter timeoutMs must be between 1 and %d",
			maximumHTTPTimeoutMS,
		)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	requestContext, cancel := context.WithTimeout(
		ctx,
		time.Duration(timeoutMS)*time.Millisecond,
	)
	defer cancel()

	headers := make([]httpexec.HeaderField, 0, len(configuration.Headers))
	for _, header := range configuration.Headers {
		if header.Enabled {
			headers = append(headers, httpexec.HeaderField{
				Name:  header.Name,
				Value: header.Value,
			})
		}
	}
	response, err := adapter.executor.Execute(
		requestContext,
		httpexec.Request{
			Method:  configuration.Method,
			URL:     configuration.URL,
			Headers: headers,
			Body:    []byte(configuration.Body),
		},
		httpexec.Options{
			RequestBodyLimit:    httpexec.DefaultMaxRequestBodyBytes,
			ResponseBodyLimit:   httpexec.DefaultMaxResponseBodyBytes,
			ResponseHeaderLimit: httpexec.DefaultMaxResponseHeaderBytes,
			InsecureSkipVerify:  configuration.InsecureSkipVerify,
		},
	)
	result = Result{
		Status:     response.Status,
		StatusCode: response.StatusCode,
		Metadata:   response.Headers.Clone(),
		Payload:    append([]byte(nil), response.Body...),
		DurationMS: response.Duration.Milliseconds(),
	}
	if err != nil {
		return result, err
	}
	return result, nil
}

func decodeHTTPConfiguration(data []byte) (HTTPConfiguration, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var configuration HTTPConfiguration
	if err := decoder.Decode(&configuration); err != nil {
		return HTTPConfiguration{}, fmt.Errorf("decode HTTP protocol configuration: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return HTTPConfiguration{}, fmt.Errorf("decode HTTP protocol configuration: multiple JSON values")
		}
		return HTTPConfiguration{}, fmt.Errorf("decode HTTP protocol configuration: %w", err)
	}
	if strings.TrimSpace(configuration.Method) == "" {
		return HTTPConfiguration{}, fmt.Errorf("HTTP protocol adapter method is required")
	}
	if strings.TrimSpace(configuration.URL) == "" {
		return HTTPConfiguration{}, fmt.Errorf("HTTP protocol adapter URL is required")
	}
	return configuration, nil
}

func containsSensitiveHTTPHeader(headers []HTTPHeader) bool {
	for _, header := range headers {
		if !header.Enabled {
			continue
		}
		normalized := strings.ToLower(strings.NewReplacer("-", "", "_", "").Replace(
			strings.TrimSpace(header.Name),
		))
		for _, marker := range []string{
			"authorization", "auth", "cookie", "setcookie", "apikey", "secret",
			"password", "passwd", "token", "session", "jwt", "bearer",
			"credential", "privatekey",
		} {
			if strings.Contains(normalized, marker) {
				return true
			}
		}
	}
	return false
}

var _ Adapter = (*HTTPAdapter)(nil)
