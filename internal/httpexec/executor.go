package httpexec

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Executor owns any transport clones it creates and is safe for sequential or
// concurrent Execute calls. CloseIdleConnections may be called repeatedly.
type Executor struct {
	client              *http.Client
	http1Client         *http.Client
	insecureClient      *http.Client
	insecureHTTP1Client *http.Client
	closeIdle           []func()
}

// NewExecutor creates the shared transport adapter. When config.Client is nil,
// the executor owns cloned default transports with automatic compression
// disabled. A standard Transport on an injected client is cloned so this
// package can apply deterministic compression and header-limit behavior
// without mutating or closing caller-owned resources. Custom RoundTrippers are
// used as-is.
func NewExecutor(config ExecutorConfig) *Executor {
	headerLimit := config.MaxResponseHeaderBytes
	if headerLimit <= 0 {
		headerLimit = DefaultMaxResponseHeaderBytes
	}
	if config.Client == nil {
		transport := cloneDefaultTransport()
		transport.DisableCompression = true
		transport.MaxResponseHeaderBytes = headerLimit
		transport.ResponseHeaderTimeout = 0
		if transport.TLSHandshakeTimeout > 0 && transport.TLSHandshakeTimeout < 30*time.Second {
			transport.TLSHandshakeTimeout = 30 * time.Second
		}
		http1Transport := forceHTTP1Transport(transport)
		insecureTransport := cloneInsecureTransport(transport)
		insecureHTTP1Transport := forceHTTP1Transport(insecureTransport)
		return &Executor{
			client:              &http.Client{Transport: transport},
			http1Client:         &http.Client{Transport: http1Transport},
			insecureClient:      &http.Client{Transport: insecureTransport},
			insecureHTTP1Client: &http.Client{Transport: insecureHTTP1Transport},
			closeIdle: []func(){
				transport.CloseIdleConnections,
				http1Transport.CloseIdleConnections,
				insecureTransport.CloseIdleConnections,
				insecureHTTP1Transport.CloseIdleConnections,
			},
		}
	}

	executor := &Executor{client: config.Client}
	if transport, ok := effectiveTransport(config.Client).(*http.Transport); ok {
		normalTransport := transport.Clone()
		normalTransport.DisableCompression = true
		if normalTransport.MaxResponseHeaderBytes <= 0 ||
			normalTransport.MaxResponseHeaderBytes > headerLimit {
			normalTransport.MaxResponseHeaderBytes = headerLimit
		}
		normalClient := *config.Client
		normalClient.Transport = normalTransport
		http1Transport := forceHTTP1Transport(normalTransport)
		http1Client := normalClient
		http1Client.Transport = http1Transport
		insecureTransport := cloneInsecureTransport(normalTransport)
		insecureClient := normalClient
		insecureClient.Transport = insecureTransport
		insecureHTTP1Transport := forceHTTP1Transport(insecureTransport)
		insecureHTTP1Client := normalClient
		insecureHTTP1Client.Transport = insecureHTTP1Transport
		executor.client = &normalClient
		executor.http1Client = &http1Client
		executor.insecureClient = &insecureClient
		executor.insecureHTTP1Client = &insecureHTTP1Client
		executor.closeIdle = []func(){
			normalTransport.CloseIdleConnections,
			http1Transport.CloseIdleConnections,
			insecureTransport.CloseIdleConnections,
			insecureHTTP1Transport.CloseIdleConnections,
		}
	}
	return executor
}

// CloseIdleConnections releases only transport clones owned by this executor.
func (executor *Executor) CloseIdleConnections() {
	if executor == nil {
		return
	}
	for _, closeIdle := range executor.closeIdle {
		closeIdle()
	}
}

// Execute builds and sends one bounded HTTP request.
func (executor *Executor) Execute(
	ctx context.Context,
	input Request,
	options Options,
) (result Response, err error) {
	started := time.Now()
	defer func() {
		result.Duration = time.Since(started)
	}()
	if ctx == nil {
		ctx = context.Background()
	}
	request, forceHTTP1, err := buildRequest(ctx, input, options)
	if err != nil {
		return result, fmt.Errorf("build HTTP request: %w", err)
	}

	client, err := executor.clientFor(
		forceHTTP1,
		options.InsecureSkipVerify,
		options.RedirectPolicy,
	)
	if err != nil {
		return result, fmt.Errorf("prepare HTTP client: %w", err)
	}
	response, err := client.Do(request)
	if err != nil {
		if response != nil && response.Body != nil {
			_ = response.Body.Close()
		}
		if responseHeaderLimitExceeded(err) {
			return result, fmt.Errorf(
				"send HTTP request: %w: %v",
				ErrResponseHeadersTooLarge,
				err,
			)
		}
		return result, fmt.Errorf("send HTTP request: %w", err)
	}
	defer response.Body.Close()

	result.StatusCode = response.StatusCode
	result.Status = response.Status
	result.Protocol = response.Proto
	result.Headers = response.Header.Clone()
	result.Cookies = response.Cookies()
	if response.TLS != nil {
		state := *response.TLS
		result.TLS = &state
	}

	headerLimit := normalizedLimit(
		options.ResponseHeaderLimit,
		DefaultMaxResponseHeaderBytes,
	)
	if ResponseHeadersExceed(response.Header, headerLimit) {
		return result, fmt.Errorf(
			"%w: maximum is %d bytes",
			ErrResponseHeadersTooLarge,
			headerLimit,
		)
	}
	if !responseCanHaveBody(
		input.Method,
		response.StatusCode,
		response.ContentLength,
	) {
		return result, nil
	}

	responseLimit := normalizedLimit(
		options.ResponseBodyLimit,
		DefaultMaxResponseBodyBytes,
	)
	if response.ContentLength > responseLimit {
		return result, fmt.Errorf(
			"%w: maximum is %d bytes",
			ErrResponseBodyTooLarge,
			responseLimit,
		)
	}
	encoded, err := readBounded(response.Body, responseLimit)
	if err != nil {
		if err == ErrResponseBodyTooLarge {
			return result, fmt.Errorf(
				"%w: maximum is %d bytes",
				ErrResponseBodyTooLarge,
				responseLimit,
			)
		}
		return result, fmt.Errorf("read HTTP response: %w", err)
	}
	if options.DisableContentDecoding {
		result.Body = encoded
		return result, nil
	}

	maxEncodings := options.MaxContentEncodings
	if maxEncodings <= 0 {
		maxEncodings = DefaultMaxContentEncoding
	}
	encodings, err := contentEncodings(response.Header, maxEncodings)
	if err != nil {
		return result, err
	}
	decoded, err := decodeContentEncodedBody(
		ctx,
		encoded,
		encodings,
		responseLimit,
	)
	if err != nil {
		if err == ErrResponseBodyTooLarge {
			return result, fmt.Errorf(
				"%w: maximum is %d bytes",
				ErrResponseBodyTooLarge,
				responseLimit,
			)
		}
		return result, err
	}
	result.Body = decoded
	return result, nil
}

func (executor *Executor) clientFor(
	forceHTTP1 bool,
	insecureSkipVerify bool,
	redirectPolicy RedirectPolicy,
) (*http.Client, error) {
	base := http.DefaultClient
	if insecureSkipVerify {
		if executor == nil || executor.insecureClient == nil {
			return nil, ErrInsecureTLSUnsupported
		}
		base = executor.insecureClient
		if forceHTTP1 && executor.insecureHTTP1Client != nil {
			base = executor.insecureHTTP1Client
		}
	} else {
		if executor != nil && executor.client != nil {
			base = executor.client
		}
		if forceHTTP1 && executor != nil && executor.http1Client != nil {
			base = executor.http1Client
		}
	}
	client := *base
	if redirectPolicy == StopAtFirstResponse {
		client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}
	return &client, nil
}

func cloneDefaultTransport() *http.Transport {
	if transport, ok := http.DefaultTransport.(*http.Transport); ok {
		return transport.Clone()
	}
	return &http.Transport{Proxy: http.ProxyFromEnvironment}
}

func cloneInsecureTransport(transport *http.Transport) *http.Transport {
	cloned := transport.Clone()
	tlsConfig := cloned.TLSClientConfig
	if tlsConfig == nil {
		tlsConfig = &tls.Config{}
	} else {
		tlsConfig = tlsConfig.Clone()
	}
	// This transport is selected only for an explicit per-request opt-in and
	// never shares its connection pool with certificate-verified requests.
	tlsConfig.InsecureSkipVerify = true //nolint:gosec
	cloned.TLSClientConfig = tlsConfig
	return cloned
}

func effectiveTransport(client *http.Client) http.RoundTripper {
	if client != nil && client.Transport != nil {
		return client.Transport
	}
	return http.DefaultTransport
}

func normalizedLimit(value, fallback int64) int64 {
	if value <= 0 {
		return fallback
	}
	return value
}

func responseHeaderLimitExceeded(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "server response headers exceeded") ||
		strings.Contains(message, "header list too large") ||
		(strings.Contains(message, "read limit of ") &&
			strings.Contains(message, " bytes exhausted"))
}
