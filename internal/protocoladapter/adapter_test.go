package protocoladapter

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type stubAdapter struct {
	descriptor Descriptor
}

type pointerStubAdapter struct {
	descriptor Descriptor
}

func (adapter *pointerStubAdapter) Descriptor() Descriptor {
	return adapter.descriptor
}

func (*pointerStubAdapter) Execute(context.Context, Invocation, EventSink) (Result, error) {
	return Result{}, nil
}

func (adapter stubAdapter) Descriptor() Descriptor {
	return adapter.descriptor
}

func (stubAdapter) Execute(context.Context, Invocation, EventSink) (Result, error) {
	return Result{}, nil
}

func TestHTTPAdapterExecutesWithExplicitNetworkPermission(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost || request.Header.Get("X-Test") != "ready" {
			http.Error(writer, "unexpected request", http.StatusBadRequest)
			return
		}
		writer.Header().Set("X-Adapter", "http")
		writer.WriteHeader(http.StatusCreated)
		_, _ = writer.Write([]byte("created"))
	}))
	t.Cleanup(server.Close)

	configuration, err := json.Marshal(HTTPConfiguration{
		Method: http.MethodPost,
		URL:    server.URL,
		Headers: []HTTPHeader{{
			Enabled: true,
			Name:    "X-Test",
			Value:   "ready",
		}},
		Body:      `{}`,
		TimeoutMS: 2_000,
	})
	if err != nil {
		t.Fatal(err)
	}
	adapter := NewHTTPAdapter(nil)
	t.Cleanup(adapter.Close)
	result, err := adapter.Execute(context.Background(), Invocation{
		ID:                 "request-1",
		Configuration:      configuration,
		GrantedPermissions: []Permission{PermissionNetwork},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.StatusCode != http.StatusCreated ||
		string(result.Payload) != "created" ||
		len(result.Metadata["X-Adapter"]) != 1 ||
		result.Metadata["X-Adapter"][0] != "http" {
		t.Fatalf("result = %#v", result)
	}
}

func TestHTTPAdapterRequiresSensitiveCapabilities(t *testing.T) {
	t.Parallel()
	adapter := NewHTTPAdapter(nil)
	t.Cleanup(adapter.Close)

	tests := []struct {
		name          string
		configuration HTTPConfiguration
		want          string
	}{
		{
			name: "insecure TLS",
			configuration: HTTPConfiguration{
				Method:             http.MethodGet,
				URL:                "https://example.test",
				InsecureSkipVerify: true,
			},
			want: string(PermissionInsecureTLS),
		},
		{
			name: "secret header",
			configuration: HTTPConfiguration{
				Method: http.MethodGet,
				URL:    "https://example.test",
				Headers: []HTTPHeader{{
					Enabled: true,
					Name:    "X-Auth-Token",
					Value:   "Bearer secret",
				}},
			},
			want: string(PermissionSecretMaterial),
		},
	}
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			configuration, err := json.Marshal(test.configuration)
			if err != nil {
				t.Fatal(err)
			}
			_, err = adapter.Execute(context.Background(), Invocation{
				ID:                 "permission-check",
				Configuration:      configuration,
				GrantedPermissions: []Permission{PermissionNetwork},
			}, nil)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want containing %q", err, test.want)
			}
		})
	}
}

func TestInvocationRejectsPermissionNotDeclaredByAdapter(t *testing.T) {
	t.Parallel()
	descriptor := Descriptor{
		ID:           "vendor.http",
		APIVersion:   CurrentAPIVersion,
		Protocol:     ProtocolHTTP,
		DisplayName:  "HTTP",
		Capabilities: []Capability{CapabilityRequestResponse},
		Security: SecurityMetadata{
			NetworkSchemes:      []string{"http"},
			RequiredPermissions: []Permission{PermissionNetwork},
		},
	}
	err := validateInvocation(Invocation{
		ID:                 "request-1",
		Configuration:      json.RawMessage(`{}`),
		GrantedPermissions: []Permission{PermissionNetwork, PermissionSecretMaterial},
	}, descriptor)
	if err == nil || !strings.Contains(err.Error(), "undeclared permission") {
		t.Fatalf("error = %v", err)
	}
}

func TestRegistryValidatesAndCopiesDescriptors(t *testing.T) {
	t.Parallel()
	httpAdapter := NewHTTPAdapter(nil)
	t.Cleanup(httpAdapter.Close)
	registry, err := NewRegistry(httpAdapter)
	if err != nil {
		t.Fatal(err)
	}
	descriptors := registry.Descriptors()
	if len(descriptors) != 1 || descriptors[0].Protocol != ProtocolHTTP {
		t.Fatalf("descriptors = %#v", descriptors)
	}
	descriptors[0].Capabilities[0] = Capability("mutated")
	if registry.Descriptors()[0].Capabilities[0] == Capability("mutated") {
		t.Fatal("registry descriptor slice was not copied")
	}
	if resolved, ok := registry.Lookup("validex.http"); !ok || resolved == nil {
		t.Fatal("HTTP adapter was not discoverable")
	}
}

func TestRegistryRejectsUnsafeMetadata(t *testing.T) {
	t.Parallel()
	base := Descriptor{
		ID:           "vendor.websocket",
		APIVersion:   CurrentAPIVersion,
		Protocol:     ProtocolWebSocket,
		DisplayName:  "WebSocket",
		Capabilities: []Capability{CapabilityBidirectionalStream, CapabilityTLS},
		Security: SecurityMetadata{
			NetworkSchemes:      []string{"ws", "wss"},
			RequiredPermissions: []Permission{PermissionNetwork},
			OptionalPermissions: []Permission{PermissionInsecureTLS},
		},
	}
	tests := []struct {
		name       string
		descriptor Descriptor
		want       string
	}{
		{
			name: "wrong scheme",
			descriptor: func() Descriptor {
				value := cloneDescriptor(base)
				value.Security.NetworkSchemes = []string{"file"}
				return value
			}(),
			want: "cannot use network scheme",
		},
		{
			name: "missing network permission",
			descriptor: func() Descriptor {
				value := cloneDescriptor(base)
				value.Security.RequiredPermissions = nil
				return value
			}(),
			want: "must require network permission",
		},
		{
			name: "unknown capability",
			descriptor: func() Descriptor {
				value := cloneDescriptor(base)
				value.Capabilities = append(value.Capabilities, "filesystem")
				return value
			}(),
			want: "unknown capability",
		},
	}
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			_, err := NewRegistry(stubAdapter{descriptor: test.descriptor})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want containing %q", err, test.want)
			}
		})
	}
}

func TestRegistryRejectsTypedNilAdapter(t *testing.T) {
	t.Parallel()
	var adapter *pointerStubAdapter
	_, err := NewRegistry(adapter)
	if err == nil || !strings.Contains(err.Error(), "is nil") {
		t.Fatalf("error = %v", err)
	}
}
