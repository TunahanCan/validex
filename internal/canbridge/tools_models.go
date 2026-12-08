package canbridge

import "validex/internal/webhookcatcher"

// MockRoute is the desktop bridge representation of one deterministic mock
// response.
type MockRoute struct {
	ID      string            `json:"id"`
	Method  string            `json:"method"`
	Path    string            `json:"path"`
	Status  int               `json:"status"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body"`
	DelayMS int               `json:"delayMs"`
	Enabled bool              `json:"enabled"`
}

type MockHit struct {
	ID         uint64            `json:"id"`
	RouteID    string            `json:"routeId,omitempty"`
	Method     string            `json:"method"`
	Path       string            `json:"path"`
	RawQuery   string            `json:"rawQuery,omitempty"`
	Status     int               `json:"status"`
	Matched    bool              `json:"matched"`
	PathParams map[string]string `json:"pathParams,omitempty"`
	Timestamp  string            `json:"timestamp"`
	DurationMS int64             `json:"durationMs"`
}

type MockServerState struct {
	Running      bool   `json:"running"`
	Host         string `json:"host"`
	Port         int    `json:"port"`
	BaseURL      string `json:"baseUrl"`
	RouteCount   int    `json:"routeCount"`
	EnabledCount int    `json:"enabledCount"`
	HitCount     int    `json:"hitCount"`
	TotalHits    uint64 `json:"totalHits"`
	StartedAt    string `json:"startedAt,omitempty"`
	LastError    string `json:"lastError,omitempty"`
}

type MockServerSnapshot struct {
	State        MockServerState `json:"state"`
	Routes       []MockRoute     `json:"routes"`
	Hits         []MockHit       `json:"hits"`
	ImportedPath string          `json:"importedPath,omitempty"`
	Canceled     bool            `json:"canceled"`
	Error        *UserError      `json:"error,omitempty"`
}

type MockStartInput struct {
	Port       int  `json:"port"`
	EnableCORS bool `json:"enableCors"`
}

type SSEInput struct {
	OperationID        string            `json:"operationId"`
	URL                string            `json:"url"`
	Headers            map[string]string `json:"headers"`
	TimeoutMS          int               `json:"timeoutMs"`
	MaxEvents          int               `json:"maxEvents"`
	InsecureSkipVerify bool              `json:"insecureSkipVerify"`
}

type SSEEvent struct {
	Event       string `json:"event"`
	ID          string `json:"id"`
	Data        string `json:"data"`
	RetryMillis int64  `json:"retryMillis"`
	HasRetry    bool   `json:"hasRetry"`
}

type SSEResult struct {
	StatusCode int                 `json:"statusCode"`
	Headers    map[string][]string `json:"headers"`
	Events     []SSEEvent          `json:"events"`
	DurationMS int64               `json:"durationMs"`
	Error      *UserError          `json:"error,omitempty"`
}

type JWTVerificationInput struct {
	OperationID      string `json:"operationId"`
	Token            string `json:"token"`
	PEM              string `json:"pem,omitempty"`
	JWKSURL          string `json:"jwksUrl,omitempty"`
	ExpectedIssuer   string `json:"expectedIssuer,omitempty"`
	ExpectedAudience string `json:"expectedAudience,omitempty"`
	AllowRemoteJWKS  bool   `json:"allowRemoteJwks"`
	TimeoutMS        int    `json:"timeoutMs"`
}

type JWTVerificationResult struct {
	Status            string     `json:"status"`
	SignatureVerified bool       `json:"signatureVerified"`
	ClaimsMatched     bool       `json:"claimsMatched"`
	Algorithm         string     `json:"algorithm,omitempty"`
	KeyID             string     `json:"keyId,omitempty"`
	KeySource         string     `json:"keySource,omitempty"`
	Findings          []string   `json:"findings"`
	Error             *UserError `json:"error,omitempty"`
}

type WebhookStartInput struct {
	Port int `json:"port"`
}

type WebhookSampleInput struct {
	Provider string `json:"provider"` // "stripe" | "github"
	Secret   string `json:"secret,omitempty"`
}

type WebhookSampleResult struct {
	OK    bool                  `json:"ok"`
	Event *webhookcatcher.Event `json:"event,omitempty"`
	Error string                `json:"error,omitempty"`
}
