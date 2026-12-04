package diagnostics

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"

	"validex/internal/jsonnumber"
)

const (
	defaultJWKSBytes = int64(1 << 20)
	maxJWKSBytes     = int64(4 << 20)
	maxJWKSKeys      = 64
	maxJWTBytes      = 64 << 10
)

// JWTVerificationRequest supplies either an inline PEM public key or a JWKS
// URL. Remote JWKS access is opt-in; loopback HTTP remains available for local
// development and deterministic tests.
type JWTVerificationRequest struct {
	Token            string `json:"token"`
	PEM              string `json:"pem,omitempty"`
	JWKSURL          string `json:"jwksUrl,omitempty"`
	ExpectedIssuer   string `json:"expectedIssuer,omitempty"`
	ExpectedAudience string `json:"expectedAudience,omitempty"`
	AllowRemoteJWKS  bool   `json:"allowRemoteJwks"`
}

type JWTVerificationOptions struct {
	HTTPClient       *http.Client
	Timeout          time.Duration
	MaxResponseBytes int64
	Now              func() time.Time
}

type JWTVerificationResult struct {
	Status            string   `json:"status"`
	SignatureVerified bool     `json:"signatureVerified"`
	ClaimsMatched     bool     `json:"claimsMatched"`
	Algorithm         string   `json:"algorithm,omitempty"`
	KeyID             string   `json:"keyId,omitempty"`
	KeySource         string   `json:"keySource,omitempty"`
	Findings          []string `json:"findings"`
}

type parsedJWT struct {
	header       map[string]any
	payload      map[string]any
	signingInput string
	signature    []byte
	algorithm    string
	keyID        string
}

// VerifyJWT verifies supported RSA JWT signatures and optional issuer/audience
// expectations. It intentionally does not infer trust: the caller chooses the
// PEM/JWKS source and must explicitly allow non-loopback JWKS networking.
func VerifyJWT(ctx context.Context, input JWTVerificationRequest, options JWTVerificationOptions) (JWTVerificationResult, error) {
	token, err := parseJWTForVerification(input.Token)
	if err != nil {
		return JWTVerificationResult{}, err
	}
	result := JWTVerificationResult{
		Status: "not_configured", Algorithm: token.algorithm, KeyID: token.keyID,
		Findings: []string{},
	}
	if strings.TrimSpace(input.PEM) != "" && strings.TrimSpace(input.JWKSURL) != "" {
		return JWTVerificationResult{}, invalidInput("Multiple JWT key sources were provided.", "Choose either an inline PEM key or a JWKS URL.")
	}
	hash, supported := jwtHash(token.algorithm)
	if !supported {
		result.Status = "unsupported"
		result.Findings = append(result.Findings, "algorithm_not_supported")
		return result, nil
	}
	var keys []*rsa.PublicKey
	switch {
	case strings.TrimSpace(input.PEM) != "":
		key, keyErr := parseRSAPublicKeyPEM(input.PEM)
		if keyErr != nil {
			return JWTVerificationResult{}, keyErr
		}
		keys = []*rsa.PublicKey{key}
		result.KeySource = "pem"
	case strings.TrimSpace(input.JWKSURL) != "":
		keys, err = fetchJWKSKeys(ctx, input.JWKSURL, token.keyID, token.algorithm, input.AllowRemoteJWKS, options)
		if err != nil {
			return JWTVerificationResult{}, err
		}
		result.KeySource = "jwks"
	default:
		result.Findings = append(result.Findings, "verification_key_not_configured")
		return result, nil
	}
	digest, err := hashJWTSigningInput(hash, token.signingInput)
	if err != nil {
		return JWTVerificationResult{}, err
	}
	for _, key := range keys {
		if rsa.VerifyPKCS1v15(key, hash, digest, token.signature) == nil {
			result.SignatureVerified = true
			break
		}
	}
	if !result.SignatureVerified {
		result.Status = "failed"
		result.Findings = append(result.Findings, "signature_invalid")
		return result, nil
	}
	result.Findings = append(result.Findings, "signature_valid")
	now := time.Now().UTC()
	if options.Now != nil {
		now = options.Now().UTC()
	}
	result.ClaimsMatched = jwtExpectedClaimsMatch(token.payload, input.ExpectedIssuer, input.ExpectedAudience, now, &result.Findings)
	if result.ClaimsMatched {
		result.Status = "verified"
	} else {
		result.Status = "failed"
	}
	return result, nil
}

func parseJWTForVerification(raw string) (parsedJWT, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) >= len("Bearer ") && strings.EqualFold(raw[:len("Bearer ")], "Bearer ") {
		raw = strings.TrimSpace(raw[len("Bearer "):])
	}
	if raw == "" || len(raw) > maxJWTBytes {
		return parsedJWT{}, invalidInput("The JWT is empty or too large.", "Provide a compact JWT no larger than 64 KiB.")
	}
	parts := strings.Split(raw, ".")
	if len(parts) != 3 || parts[2] == "" {
		return parsedJWT{}, invalidInput("The JWT compact serialization is invalid.", "Provide a signed token with three non-empty segments.")
	}
	decodeObject := func(segment string) (map[string]any, error) {
		data, decodeErr := decodeCanonicalBase64URL(segment)
		if decodeErr != nil {
			return nil, invalidInput("A JWT segment is not valid base64url.", "Provide an unmodified compact JWT.")
		}
		value, decodeErr := decodeUniqueJSONObject(data)
		if decodeErr != nil {
			return nil, invalidInput("A JWT segment is not a JSON object.", "Use a JWT with object header and payload segments.")
		}
		return value, nil
	}
	header, err := decodeObject(parts[0])
	if err != nil {
		return parsedJWT{}, err
	}
	payload, err := decodeObject(parts[1])
	if err != nil {
		return parsedJWT{}, err
	}
	signature, err := decodeCanonicalBase64URL(parts[2])
	if err != nil {
		return parsedJWT{}, invalidInput("The JWT signature is not valid base64url.", "Provide an unmodified compact JWT.")
	}
	algorithm, _ := header["alg"].(string)
	keyID, _ := header["kid"].(string)
	if _, exists := header["crit"]; exists {
		return parsedJWT{}, invalidInput("The JWT uses unsupported critical header parameters.", "Remove unsupported crit extensions or verify the token with a compatible validator.")
	}
	if encodedPayload, exists := header["b64"]; exists {
		value, boolean := encodedPayload.(bool)
		if !boolean || !value {
			return parsedJWT{}, invalidInput("The JWT uses unsupported unencoded payload semantics.", "Use a JWT with the standard base64url-encoded payload.")
		}
	}
	if algorithm == "" {
		return parsedJWT{}, invalidInput("The JWT algorithm is missing.", "Use a signed JWT with an alg header.")
	}
	return parsedJWT{
		header: header, payload: payload, signingInput: parts[0] + "." + parts[1],
		signature: signature, algorithm: algorithm, keyID: keyID,
	}, nil
}

func decodeCanonicalBase64URL(value string) ([]byte, error) {
	if value == "" {
		return nil, fmt.Errorf("empty base64url value")
	}
	for index := 0; index < len(value); index++ {
		character := value[index]
		if !(character >= 'A' && character <= 'Z' ||
			character >= 'a' && character <= 'z' ||
			character >= '0' && character <= '9' ||
			character == '-' || character == '_') {
			return nil, fmt.Errorf("base64url value contains an invalid character")
		}
	}
	return base64.RawURLEncoding.Strict().DecodeString(value)
}

const maxJWTJSONDepth = 128

// decodeUniqueJSONObject prevents security-sensitive JWT fields from using
// encoding/json's last-value-wins behavior. Nested objects are checked too so
// consumers cannot later interpret a duplicated private claim differently.
func decodeUniqueJSONObject(data []byte) (map[string]any, error) {
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.UseNumber()
	if err := validateUniqueJSONValue(decoder, 0); err != nil {
		return nil, err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("multiple JSON values")
		}
		return nil, err
	}

	decoder = json.NewDecoder(strings.NewReader(string(data)))
	decoder.UseNumber()
	var value map[string]any
	if err := decoder.Decode(&value); err != nil || value == nil {
		if err == nil {
			err = fmt.Errorf("JWT segment is not an object")
		}
		return nil, err
	}
	return value, nil
}

func validateUniqueJSONValue(decoder *json.Decoder, depth int) error {
	if depth > maxJWTJSONDepth {
		return fmt.Errorf("JWT JSON nesting exceeds %d", maxJWTJSONDepth)
	}
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delimiter, composite := token.(json.Delim)
	if !composite {
		return nil
	}
	switch delimiter {
	case '{':
		seen := make(map[string]struct{})
		for decoder.More() {
			keyToken, keyErr := decoder.Token()
			if keyErr != nil {
				return keyErr
			}
			key, ok := keyToken.(string)
			if !ok {
				return fmt.Errorf("JSON object key is not a string")
			}
			if _, duplicate := seen[key]; duplicate {
				return fmt.Errorf("duplicate JSON field %q", key)
			}
			seen[key] = struct{}{}
			if err := validateUniqueJSONValue(decoder, depth+1); err != nil {
				return err
			}
		}
		closing, closeErr := decoder.Token()
		if closeErr != nil {
			return closeErr
		}
		if closing != json.Delim('}') {
			return fmt.Errorf("malformed JSON object")
		}
	case '[':
		for decoder.More() {
			if err := validateUniqueJSONValue(decoder, depth+1); err != nil {
				return err
			}
		}
		closing, closeErr := decoder.Token()
		if closeErr != nil {
			return closeErr
		}
		if closing != json.Delim(']') {
			return fmt.Errorf("malformed JSON array")
		}
	default:
		return fmt.Errorf("unexpected JSON delimiter %q", delimiter)
	}
	return nil
}

func jwtHash(algorithm string) (crypto.Hash, bool) {
	switch algorithm {
	case "RS256":
		return crypto.SHA256, true
	case "RS384":
		return crypto.SHA384, true
	case "RS512":
		return crypto.SHA512, true
	default:
		return 0, false
	}
}

func hashJWTSigningInput(hash crypto.Hash, input string) ([]byte, error) {
	if !hash.Available() {
		return nil, fmt.Errorf("JWT hash %v is unavailable", hash)
	}
	digest := hash.New()
	_, _ = digest.Write([]byte(input))
	return digest.Sum(nil), nil
}

func parseRSAPublicKeyPEM(value string) (*rsa.PublicKey, error) {
	if len(value) > int(defaultJWKSBytes) {
		return nil, limitExceeded("The PEM key is too large.", "Use a PEM document no larger than 1 MiB.")
	}
	block, _ := pem.Decode([]byte(value))
	if block == nil {
		return nil, invalidInput("The JWT public key is not valid PEM.", "Paste an RSA public key or certificate in PEM form.")
	}
	if key, err := x509.ParsePKIXPublicKey(block.Bytes); err == nil {
		if rsaKey, ok := key.(*rsa.PublicKey); ok {
			return validateRSAKey(rsaKey)
		}
	}
	if key, err := x509.ParsePKCS1PublicKey(block.Bytes); err == nil {
		return validateRSAKey(key)
	}
	if certificate, err := x509.ParseCertificate(block.Bytes); err == nil {
		if rsaKey, ok := certificate.PublicKey.(*rsa.PublicKey); ok {
			return validateRSAKey(rsaKey)
		}
	}
	return nil, invalidInput("The PEM document does not contain an RSA public key.", "Use an RSA public key or certificate for RS256, RS384, or RS512.")
}

func validateRSAKey(key *rsa.PublicKey) (*rsa.PublicKey, error) {
	if key == nil || key.N == nil || key.E < 3 || key.N.BitLen() < 2048 || key.N.BitLen() > 8192 {
		return nil, invalidInput("The RSA verification key size is not supported.", "Use an RSA key from 2048 through 8192 bits.")
	}
	return key, nil
}

type jwksDocument struct {
	Keys []struct {
		KTY    string   `json:"kty"`
		Use    string   `json:"use"`
		Alg    string   `json:"alg"`
		KID    string   `json:"kid"`
		KeyOps []string `json:"key_ops"`
		N      string   `json:"n"`
		E      string   `json:"e"`
	} `json:"keys"`
}

func fetchJWKSKeys(ctx context.Context, rawURL, keyID, algorithm string, allowRemote bool, options JWTVerificationOptions) ([]*rsa.PublicKey, error) {
	timeout, err := boundedTimeout(options.Timeout)
	if err != nil {
		return nil, err
	}
	requestContext, cancel := contextWithTimeout(ctx, timeout)
	defer cancel()
	target, err := validateJWKSURL(requestContext, rawURL, allowRemote)
	if err != nil {
		return nil, err
	}
	limit := options.MaxResponseBytes
	if limit == 0 {
		limit = defaultJWKSBytes
	}
	if limit < 1 || limit > maxJWKSBytes {
		return nil, invalidInput("The JWKS response limit is outside the supported range.", "Use from 1 byte through 4 MiB.")
	}
	client := cloneHTTPClient(options.HTTPClient, timeout)
	client.Transport = pinnedJWKSTransport(target)
	origin := target.url.Scheme + "://" + target.url.Host
	client.CheckRedirect = func(request *http.Request, via []*http.Request) error {
		if len(via) >= 3 || request.URL.Scheme+"://"+request.URL.Host != origin {
			return fmt.Errorf("JWKS redirect left the trusted origin")
		}
		return nil
	}
	request, err := http.NewRequestWithContext(requestContext, http.MethodGet, target.url.String(), nil)
	if err != nil {
		return nil, invalidInput("The JWKS request could not be created.", "Check the JWKS URL.")
	}
	request.Header.Set("Accept", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return nil, requestFailed(err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, requestFailed(fmt.Errorf("JWKS returned HTTP %d", response.StatusCode))
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, requestFailed(err)
	}
	if int64(len(data)) > limit {
		return nil, responseTooLarge(limit)
	}
	var document jwksDocument
	if json.Unmarshal(data, &document) != nil || len(document.Keys) == 0 {
		return nil, newDiagnosticError(CodeInvalidResponse, "The JWKS response is not a non-empty key set.", "Check the provider's JWKS endpoint.", nil)
	}
	if len(document.Keys) > maxJWKSKeys {
		return nil, limitExceeded("The JWKS contains too many keys.", "Use a key set with at most 64 keys.")
	}
	keys := make([]*rsa.PublicKey, 0, len(document.Keys))
	for _, candidate := range document.Keys {
		if candidate.KTY != "RSA" || (candidate.Use != "" && candidate.Use != "sig") ||
			(candidate.Alg != "" && candidate.Alg != algorithm) ||
			(len(candidate.KeyOps) > 0 && !slices.Contains(candidate.KeyOps, "verify")) ||
			(keyID != "" && candidate.KID != keyID) {
			continue
		}
		key, keyErr := rsaKeyFromJWK(candidate.N, candidate.E)
		if keyErr == nil {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		return nil, newDiagnosticError(CodeInvalidResponse, "No matching RSA verification key was found in JWKS.", "Check the token kid and the provider's active signing keys.", nil)
	}
	return keys, nil
}

type jwksNetworkTarget struct {
	url       *url.URL
	addresses []net.IP
}

func validateJWKSURL(ctx context.Context, raw string, allowRemote bool) (jwksNetworkTarget, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.Fragment != "" {
		return jwksNetworkTarget{}, invalidInput("The JWKS URL is invalid.", "Use an absolute URL without credentials or fragments.")
	}
	hostname := strings.ToLower(parsed.Hostname())
	loopback := hostname == "localhost"
	addresses := make([]net.IP, 0)
	literalAddress := net.ParseIP(hostname)
	if literalAddress != nil {
		loopback = literalAddress.IsLoopback()
	}
	if parsed.Scheme != "https" && !(parsed.Scheme == "http" && loopback) {
		return jwksNetworkTarget{}, invalidInput("The JWKS URL must use HTTPS.", "Only loopback development endpoints may use HTTP.")
	}
	if !loopback && !allowRemote {
		return jwksNetworkTarget{}, newDiagnosticError(CodeUnsafeMethod, "Remote JWKS access is disabled by default.", "Explicitly allow remote JWKS retrieval after reviewing the issuer URL.", nil)
	}
	if literalAddress != nil {
		address := literalAddress
		addresses = append(addresses, address)
	} else {
		resolved, resolveErr := net.DefaultResolver.LookupIPAddr(ctx, hostname)
		if resolveErr != nil {
			return jwksNetworkTarget{}, requestFailed(fmt.Errorf("JWKS host resolution failed: %w", resolveErr))
		}
		if len(resolved) == 0 {
			return jwksNetworkTarget{}, requestFailed(fmt.Errorf("JWKS host resolution returned no addresses"))
		}
		for _, address := range resolved {
			addresses = append(addresses, address.IP)
		}
	}
	for _, address := range addresses {
		if loopback {
			if !address.IsLoopback() {
				return jwksNetworkTarget{}, invalidInput("The loopback JWKS hostname resolved outside loopback.", "Use a stable loopback address for local development.")
			}
			continue
		}
		if !isPublicJWKSAddress(address) {
			return jwksNetworkTarget{}, invalidInput("The JWKS hostname resolves to a non-public network address.", "Use a public HTTPS endpoint or a loopback development endpoint.")
		}
	}
	return jwksNetworkTarget{url: parsed, addresses: addresses}, nil
}

var nonPublicJWKSPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("224.0.0.0/4"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("::/128"),
	netip.MustParsePrefix("::/96"),
	netip.MustParsePrefix("::1/128"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("fc00::/7"),
	netip.MustParsePrefix("fec0::/10"),
	netip.MustParsePrefix("fe80::/10"),
	netip.MustParsePrefix("ff00::/8"),
	netip.MustParsePrefix("2001:2::/48"),
	netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
}

func isPublicJWKSAddress(value net.IP) bool {
	address, ok := netip.AddrFromSlice(value)
	if !ok {
		return false
	}
	address = address.Unmap()
	for _, prefix := range nonPublicJWKSPrefixes {
		if prefix.Contains(address) {
			return false
		}
	}
	return address.IsGlobalUnicast()
}

func pinnedJWKSTransport(target jwksNetworkTarget) http.RoundTripper {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.MaxResponseHeaderBytes = maxResponseHeaderBytes
	dialer := &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil || !strings.EqualFold(strings.TrimSuffix(host, "."), strings.TrimSuffix(target.url.Hostname(), ".")) {
			return nil, fmt.Errorf("JWKS transport refused an unexpected host")
		}
		var lastErr error
		for _, ip := range target.addresses {
			connection, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if dialErr == nil {
				return connection, nil
			}
			lastErr = dialErr
		}
		return nil, lastErr
	}
	return transport
}

func rsaKeyFromJWK(modulus, exponent string) (*rsa.PublicKey, error) {
	nBytes, err := decodeCanonicalBase64URL(modulus)
	if err != nil || len(nBytes) == 0 {
		return nil, fmt.Errorf("invalid RSA modulus")
	}
	eBytes, err := decodeCanonicalBase64URL(exponent)
	if err != nil || len(eBytes) == 0 || len(eBytes) > 4 {
		return nil, fmt.Errorf("invalid RSA exponent")
	}
	buffer := make([]byte, 4)
	copy(buffer[4-len(eBytes):], eBytes)
	key := &rsa.PublicKey{N: new(big.Int).SetBytes(nBytes), E: int(binary.BigEndian.Uint32(buffer))}
	return validateRSAKey(key)
}

func jwtExpectedClaimsMatch(payload map[string]any, expectedIssuer, expectedAudience string, now time.Time, findings *[]string) bool {
	matched := true
	expectedIssuer = strings.TrimSpace(expectedIssuer)
	if expectedIssuer != "" {
		issuer, _ := payload["iss"].(string)
		if issuer != expectedIssuer {
			matched = false
			*findings = append(*findings, "issuer_mismatch")
		} else {
			*findings = append(*findings, "issuer_matched")
		}
	}
	expectedAudience = strings.TrimSpace(expectedAudience)
	rawAudience, audiencePresent := payload["aud"]
	audiences, audienceValid := jwtAudienceValues(rawAudience)
	if audiencePresent && !audienceValid {
		matched = false
		*findings = append(*findings, "invalid_audience")
	}
	if expectedAudience != "" {
		found := false
		if audienceValid {
			found = slices.Contains(audiences, expectedAudience)
		}
		if !found {
			matched = false
			if audienceValid {
				*findings = append(*findings, "audience_mismatch")
			}
		} else {
			*findings = append(*findings, "audience_matched")
		}
	}
	if rawExpiration, exists := payload["exp"]; exists {
		expiration, ok := numericJWTClaim(rawExpiration)
		if !ok {
			matched = false
			*findings = append(*findings, "invalid_exp", "invalid_numeric_date")
		} else if currentNumericDate(now).Cmp(expiration) >= 0 {
			matched = false
			*findings = append(*findings, "token_expired")
		} else {
			*findings = append(*findings, "expiration_valid")
		}
	}
	if rawNotBefore, exists := payload["nbf"]; exists {
		notBefore, ok := numericJWTClaim(rawNotBefore)
		if !ok {
			matched = false
			*findings = append(*findings, "invalid_nbf", "invalid_numeric_date")
		} else if currentNumericDate(now).Cmp(notBefore) < 0 {
			matched = false
			*findings = append(*findings, "token_not_yet_valid")
		} else {
			*findings = append(*findings, "not_before_valid")
		}
	}
	return matched
}

func jwtAudienceValues(value any) ([]string, bool) {
	switch audience := value.(type) {
	case string:
		return []string{audience}, audience != ""
	case []any:
		values := make([]string, 0, len(audience))
		for _, item := range audience {
			text, ok := item.(string)
			if !ok || text == "" {
				return nil, false
			}
			values = append(values, text)
		}
		return values, true
	default:
		return nil, false
	}
}

func numericJWTClaim(value any) (*big.Rat, bool) {
	return jsonnumber.Rat(value, jsonnumber.Limits{MaxBytes: 128, MaxAbsExponent: 18})
}

func currentNumericDate(value time.Time) *big.Rat {
	seconds := new(big.Rat).SetInt64(value.Unix())
	fraction := new(big.Rat).SetFrac(
		big.NewInt(int64(value.Nanosecond())),
		big.NewInt(int64(time.Second)),
	)
	return seconds.Add(seconds, fraction)
}
