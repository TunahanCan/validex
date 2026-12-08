// Package protocoladapter defines the host-neutral boundary used by protocol
// implementations. Adapters receive bounded JSON configuration and explicit
// permissions; protocol-specific UI and bridge code stay outside this package.
package protocoladapter

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"
)

const (
	// CurrentAPIVersion is bumped only when the adapter boundary is no longer
	// backwards compatible.
	CurrentAPIVersion     = "1"
	maxConfigurationBytes = 8 << 20
)

// Protocol is the wire protocol implemented by an adapter.
type Protocol string

const (
	ProtocolHTTP      Protocol = "http"
	ProtocolWebSocket Protocol = "websocket"
	ProtocolSSE       Protocol = "sse"
	ProtocolGRPC      Protocol = "grpc"
)

// Capability describes behavior without granting the adapter any authority.
type Capability string

const (
	CapabilityRequestResponse     Capability = "request_response"
	CapabilityClientStreaming     Capability = "client_streaming"
	CapabilityServerStreaming     Capability = "server_streaming"
	CapabilityBidirectionalStream Capability = "bidirectional_streaming"
	CapabilityCustomHeaders       Capability = "custom_headers"
	CapabilityRequestBody         Capability = "request_body"
	CapabilityTLS                 Capability = "tls"
	CapabilityTrailers            Capability = "trailers"
)

// Permission is host authority that must be granted explicitly per invocation.
// Descriptors advertise required and optional permissions; they never grant
// permissions themselves.
type Permission string

const (
	PermissionNetwork        Permission = "network"
	PermissionInsecureTLS    Permission = "insecure_tls"
	PermissionSecretMaterial Permission = "secret_material"
)

// SecurityMetadata lets a host render an informed consent boundary before an
// adapter runs. Slices are copied when descriptors enter a Registry.
type SecurityMetadata struct {
	NetworkSchemes        []string     `json:"networkSchemes"`
	RequiredPermissions   []Permission `json:"requiredPermissions"`
	OptionalPermissions   []Permission `json:"optionalPermissions,omitempty"`
	AcceptsSecretMaterial bool         `json:"acceptsSecretMaterial"`
}

// Descriptor is stable discovery metadata for one adapter implementation.
type Descriptor struct {
	ID           string           `json:"id"`
	APIVersion   string           `json:"apiVersion"`
	Protocol     Protocol         `json:"protocol"`
	DisplayName  string           `json:"displayName"`
	Capabilities []Capability     `json:"capabilities"`
	Security     SecurityMetadata `json:"security"`
}

// Invocation is one bounded adapter call. Configuration is intentionally
// protocol-specific JSON. The adapter must decode it strictly and the host must
// grant every authority needed by the invocation.
type Invocation struct {
	ID                 string
	Configuration      json.RawMessage
	GrantedPermissions []Permission
}

// Event is an optional streaming observation emitted while an invocation is
// running. Unary adapters may return only Result.
type Event struct {
	Sequence uint64              `json:"sequence"`
	Kind     string              `json:"kind"`
	Metadata map[string][]string `json:"metadata,omitempty"`
	Payload  []byte              `json:"payload,omitempty"`
}

// EventSink receives adapter events synchronously. Returning an error asks the
// adapter to stop and propagate that error.
type EventSink interface {
	Emit(context.Context, Event) error
}

// EventSinkFunc adapts a function to EventSink.
type EventSinkFunc func(context.Context, Event) error

func (function EventSinkFunc) Emit(ctx context.Context, event Event) error {
	if function == nil {
		return nil
	}
	return function(ctx, event)
}

// Result is the protocol-neutral terminal result. Metadata represents response
// headers or trailers; Payload remains bytes so adapters never corrupt binary
// frames by forcing UTF-8.
type Result struct {
	Status     string              `json:"status,omitempty"`
	StatusCode int                 `json:"statusCode,omitempty"`
	Metadata   map[string][]string `json:"metadata,omitempty"`
	Payload    []byte              `json:"payload,omitempty"`
	DurationMS int64               `json:"durationMs"`
}

// Adapter is implemented by built-in and isolated protocol providers.
type Adapter interface {
	Descriptor() Descriptor
	Execute(context.Context, Invocation, EventSink) (Result, error)
}

var adapterIDPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(?:[.-][a-z0-9]+)*$`)

var knownCapabilities = map[Capability]struct{}{
	CapabilityRequestResponse:     {},
	CapabilityClientStreaming:     {},
	CapabilityServerStreaming:     {},
	CapabilityBidirectionalStream: {},
	CapabilityCustomHeaders:       {},
	CapabilityRequestBody:         {},
	CapabilityTLS:                 {},
	CapabilityTrailers:            {},
}

var knownPermissions = map[Permission]struct{}{
	PermissionNetwork:        {},
	PermissionInsecureTLS:    {},
	PermissionSecretMaterial: {},
}

var schemesByProtocol = map[Protocol]map[string]struct{}{
	ProtocolHTTP:      {"http": {}, "https": {}},
	ProtocolWebSocket: {"ws": {}, "wss": {}},
	ProtocolSSE:       {"http": {}, "https": {}},
	ProtocolGRPC:      {"http": {}, "https": {}},
}

// ValidateDescriptor rejects ambiguous or over-broad discovery metadata.
func ValidateDescriptor(descriptor Descriptor) error {
	if len(descriptor.ID) > 128 || !adapterIDPattern.MatchString(descriptor.ID) {
		return fmt.Errorf("protocol adapter id %q is invalid", descriptor.ID)
	}
	if descriptor.APIVersion != CurrentAPIVersion {
		return fmt.Errorf(
			"protocol adapter %q uses API version %q; supported version is %q",
			descriptor.ID,
			descriptor.APIVersion,
			CurrentAPIVersion,
		)
	}
	if strings.TrimSpace(descriptor.DisplayName) == "" ||
		descriptor.DisplayName != strings.TrimSpace(descriptor.DisplayName) ||
		len(descriptor.DisplayName) > 128 || strings.ContainsAny(descriptor.DisplayName, "\r\n\x00") {
		return fmt.Errorf("protocol adapter %q has an invalid display name", descriptor.ID)
	}
	allowedSchemes, knownProtocol := schemesByProtocol[descriptor.Protocol]
	if !knownProtocol {
		return fmt.Errorf(
			"protocol adapter %q uses unknown protocol %q",
			descriptor.ID,
			descriptor.Protocol,
		)
	}
	if err := validateCapabilities(descriptor); err != nil {
		return err
	}
	if err := validatePermissions(descriptor); err != nil {
		return err
	}
	if len(descriptor.Security.NetworkSchemes) == 0 {
		return fmt.Errorf("protocol adapter %q declares no network schemes", descriptor.ID)
	}
	seenSchemes := make(map[string]struct{}, len(descriptor.Security.NetworkSchemes))
	for _, scheme := range descriptor.Security.NetworkSchemes {
		if scheme != strings.ToLower(strings.TrimSpace(scheme)) {
			return fmt.Errorf("protocol adapter %q has invalid network scheme %q", descriptor.ID, scheme)
		}
		if _, ok := allowedSchemes[scheme]; !ok {
			return fmt.Errorf(
				"protocol adapter %q cannot use network scheme %q for protocol %q",
				descriptor.ID,
				scheme,
				descriptor.Protocol,
			)
		}
		if _, duplicate := seenSchemes[scheme]; duplicate {
			return fmt.Errorf("protocol adapter %q repeats network scheme %q", descriptor.ID, scheme)
		}
		seenSchemes[scheme] = struct{}{}
	}
	if !containsPermission(descriptor.Security.RequiredPermissions, PermissionNetwork) {
		return fmt.Errorf("protocol adapter %q must require network permission", descriptor.ID)
	}
	declaresInsecureTLS := containsPermission(
		descriptor.Security.RequiredPermissions,
		PermissionInsecureTLS,
	) || containsPermission(
		descriptor.Security.OptionalPermissions,
		PermissionInsecureTLS,
	)
	if declaresInsecureTLS &&
		!containsCapability(descriptor.Capabilities, CapabilityTLS) {
		return fmt.Errorf("protocol adapter %q allows insecure TLS without TLS capability", descriptor.ID)
	}
	declaresSecretMaterial := containsPermission(
		descriptor.Security.OptionalPermissions,
		PermissionSecretMaterial,
	) || containsPermission(
		descriptor.Security.RequiredPermissions,
		PermissionSecretMaterial,
	)
	if descriptor.Security.AcceptsSecretMaterial != declaresSecretMaterial {
		return fmt.Errorf(
			"protocol adapter %q secret metadata and permission declaration disagree",
			descriptor.ID,
		)
	}
	return nil
}

func validateCapabilities(descriptor Descriptor) error {
	if len(descriptor.Capabilities) == 0 {
		return fmt.Errorf("protocol adapter %q declares no capabilities", descriptor.ID)
	}
	seen := make(map[Capability]struct{}, len(descriptor.Capabilities))
	for _, capability := range descriptor.Capabilities {
		if _, ok := knownCapabilities[capability]; !ok {
			return fmt.Errorf("protocol adapter %q declares unknown capability %q", descriptor.ID, capability)
		}
		if _, duplicate := seen[capability]; duplicate {
			return fmt.Errorf("protocol adapter %q repeats capability %q", descriptor.ID, capability)
		}
		seen[capability] = struct{}{}
	}
	return nil
}

func validatePermissions(descriptor Descriptor) error {
	seen := make(map[Permission]string)
	groups := []struct {
		name        string
		permissions []Permission
	}{
		{"required", descriptor.Security.RequiredPermissions},
		{"optional", descriptor.Security.OptionalPermissions},
	}
	for _, group := range groups {
		for _, permission := range group.permissions {
			if _, ok := knownPermissions[permission]; !ok {
				return fmt.Errorf("protocol adapter %q declares unknown permission %q", descriptor.ID, permission)
			}
			if previous, duplicate := seen[permission]; duplicate {
				return fmt.Errorf(
					"protocol adapter %q repeats permission %q in %s and %s sets",
					descriptor.ID,
					permission,
					previous,
					group.name,
				)
			}
			seen[permission] = group.name
		}
	}
	return nil
}

func containsCapability(values []Capability, target Capability) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func containsPermission(values []Permission, target Permission) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func validateInvocation(invocation Invocation, descriptor Descriptor) error {
	if strings.TrimSpace(invocation.ID) == "" || len(invocation.ID) > 256 {
		return fmt.Errorf("protocol adapter invocation id is invalid")
	}
	if len(invocation.Configuration) == 0 {
		return fmt.Errorf("protocol adapter invocation configuration is required")
	}
	if len(invocation.Configuration) > maxConfigurationBytes {
		return fmt.Errorf("protocol adapter invocation configuration exceeds %d bytes", maxConfigurationBytes)
	}
	granted := make(map[Permission]struct{}, len(invocation.GrantedPermissions))
	declared := make(map[Permission]struct{},
		len(descriptor.Security.RequiredPermissions)+len(descriptor.Security.OptionalPermissions))
	for _, permission := range descriptor.Security.RequiredPermissions {
		declared[permission] = struct{}{}
	}
	for _, permission := range descriptor.Security.OptionalPermissions {
		declared[permission] = struct{}{}
	}
	for _, permission := range invocation.GrantedPermissions {
		if _, known := knownPermissions[permission]; !known {
			return fmt.Errorf("protocol adapter invocation grants unknown permission %q", permission)
		}
		if _, advertised := declared[permission]; !advertised {
			return fmt.Errorf(
				"protocol adapter invocation grants undeclared permission %q",
				permission,
			)
		}
		if _, duplicate := granted[permission]; duplicate {
			return fmt.Errorf("protocol adapter invocation repeats permission %q", permission)
		}
		granted[permission] = struct{}{}
	}
	for _, permission := range descriptor.Security.RequiredPermissions {
		if _, ok := granted[permission]; !ok {
			return fmt.Errorf("protocol adapter invocation requires permission %q", permission)
		}
	}
	return nil
}

func hasGrantedPermission(invocation Invocation, target Permission) bool {
	for _, permission := range invocation.GrantedPermissions {
		if permission == target {
			return true
		}
	}
	return false
}

func cloneDescriptor(descriptor Descriptor) Descriptor {
	descriptor.Capabilities = append([]Capability(nil), descriptor.Capabilities...)
	descriptor.Security.NetworkSchemes = append([]string(nil), descriptor.Security.NetworkSchemes...)
	descriptor.Security.RequiredPermissions = append(
		[]Permission(nil),
		descriptor.Security.RequiredPermissions...,
	)
	descriptor.Security.OptionalPermissions = append(
		[]Permission(nil),
		descriptor.Security.OptionalPermissions...,
	)
	return descriptor
}

// Registry is an immutable, deterministic adapter catalog.
type Registry struct {
	ordered []registryEntry
	byID    map[string]Adapter
}

type registryEntry struct {
	adapter    Adapter
	descriptor Descriptor
}

// NewRegistry validates adapters and rejects duplicate identities.
func NewRegistry(adapters ...Adapter) (*Registry, error) {
	registry := &Registry{byID: make(map[string]Adapter, len(adapters))}
	for index, adapter := range adapters {
		if adapter == nil || isNilAdapter(adapter) {
			return nil, fmt.Errorf("protocol adapter %d is nil", index)
		}
		descriptor := adapter.Descriptor()
		if err := ValidateDescriptor(descriptor); err != nil {
			return nil, err
		}
		if _, duplicate := registry.byID[descriptor.ID]; duplicate {
			return nil, fmt.Errorf("duplicate protocol adapter id %q", descriptor.ID)
		}
		registry.byID[descriptor.ID] = adapter
		registry.ordered = append(registry.ordered, registryEntry{
			adapter:    adapter,
			descriptor: cloneDescriptor(descriptor),
		})
	}
	sort.SliceStable(registry.ordered, func(left, right int) bool {
		return registry.ordered[left].descriptor.ID < registry.ordered[right].descriptor.ID
	})
	return registry, nil
}

func isNilAdapter(adapter Adapter) bool {
	value := reflect.ValueOf(adapter)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map,
		reflect.Pointer, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}

// Lookup resolves one adapter without exposing the registry map.
func (registry *Registry) Lookup(id string) (Adapter, bool) {
	if registry == nil {
		return nil, false
	}
	adapter, ok := registry.byID[id]
	return adapter, ok
}

// Descriptors returns defensive copies in deterministic ID order.
func (registry *Registry) Descriptors() []Descriptor {
	if registry == nil {
		return []Descriptor{}
	}
	result := make([]Descriptor, 0, len(registry.ordered))
	for _, entry := range registry.ordered {
		result = append(result, cloneDescriptor(entry.descriptor))
	}
	return result
}
