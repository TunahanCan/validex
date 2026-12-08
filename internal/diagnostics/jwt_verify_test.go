package diagnostics

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestVerifyJWTWithPEMAndExpectedClaims(t *testing.T) {
	t.Parallel()
	key, token := signedTestJWT(t, "key-1", map[string]any{
		"iss": "https://issuer.example", "aud": []string{"validex", "other"},
	})
	encoded, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	result, err := VerifyJWT(context.Background(), JWTVerificationRequest{
		Token: "Bearer " + token, PEM: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: encoded})),
		ExpectedIssuer: "https://issuer.example", ExpectedAudience: "validex",
	}, JWTVerificationOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "verified" || !result.SignatureVerified || !result.ClaimsMatched || result.KeySource != "pem" {
		t.Fatalf("PEM verification = %#v", result)
	}
}

func TestVerifyJWTWithLoopbackJWKSAndRejectsPrivateRemote(t *testing.T) {
	t.Parallel()
	key, token := signedTestJWT(t, "key-2", map[string]any{"iss": "issuer"})
	exponent := make([]byte, 4)
	binary.BigEndian.PutUint32(exponent, uint32(key.PublicKey.E))
	exponent = exponent[1:]
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		algorithm := "RS256"
		if request.URL.Query().Get("wrongAlg") == "1" {
			algorithm = "RS512"
		}
		keyOperations := []string(nil)
		if request.URL.Query().Get("noVerify") == "1" {
			keyOperations = []string{"sign"}
		}
		_ = json.NewEncoder(response).Encode(map[string]any{"keys": []map[string]any{{
			"kty": "RSA", "use": "sig", "kid": "key-2", "alg": algorithm,
			"key_ops": keyOperations,
			"n":       base64.RawURLEncoding.EncodeToString(key.PublicKey.N.Bytes()),
			"e":       base64.RawURLEncoding.EncodeToString(exponent),
		}}})
	}))
	defer server.Close()
	result, err := VerifyJWT(context.Background(), JWTVerificationRequest{Token: token, JWKSURL: server.URL}, JWTVerificationOptions{})
	if err != nil || result.Status != "verified" || result.KeySource != "jwks" {
		t.Fatalf("JWKS verification = %#v, %v", result, err)
	}
	_, err = VerifyJWT(context.Background(), JWTVerificationRequest{Token: token, JWKSURL: server.URL + "?wrongAlg=1"}, JWTVerificationOptions{})
	if ErrorCode(err) != CodeInvalidResponse {
		t.Fatalf("mismatched JWK alg error = %v", err)
	}
	_, err = VerifyJWT(context.Background(), JWTVerificationRequest{Token: token, JWKSURL: server.URL + "?noVerify=1"}, JWTVerificationOptions{})
	if ErrorCode(err) != CodeInvalidResponse {
		t.Fatalf("JWK key_ops error = %v", err)
	}
	_, err = VerifyJWT(context.Background(), JWTVerificationRequest{Token: token, JWKSURL: "https://10.0.0.1/keys", AllowRemoteJWKS: true}, JWTVerificationOptions{})
	if ErrorCode(err) != CodeInvalidInput {
		t.Fatalf("private JWKS error = %v", err)
	}
}

func TestVerifyJWTRejectsUnsupportedCriticalHeader(t *testing.T) {
	t.Parallel()
	encode := func(value any) string {
		data, _ := json.Marshal(value)
		return base64.RawURLEncoding.EncodeToString(data)
	}
	for _, critical := range [][]string{{}, {"b64"}} {
		token := encode(map[string]any{"alg": "RS256", "crit": critical, "b64": false}) +
			"." + encode(map[string]any{}) + ".AA"
		_, err := VerifyJWT(context.Background(), JWTVerificationRequest{Token: token}, JWTVerificationOptions{})
		if ErrorCode(err) != CodeInvalidInput {
			t.Fatalf("critical header %#v error = %v", critical, err)
		}
	}
}

func TestVerifyJWTRejectsDuplicateKeysAndUnencodedPayloads(t *testing.T) {
	t.Parallel()
	encodeRaw := func(value string) string {
		return base64.RawURLEncoding.EncodeToString([]byte(value))
	}
	tests := []struct {
		name    string
		header  string
		payload string
	}{
		{name: "duplicate algorithm", header: `{"alg":"RS256","alg":"RS512"}`, payload: `{}`},
		{name: "duplicate claim", header: `{"alg":"RS256"}`, payload: `{"iss":"trusted","iss":"attacker"}`},
		{name: "nested duplicate claim", header: `{"alg":"RS256"}`, payload: `{"private":{"role":"reader","role":"admin"}}`},
		{name: "unencoded payload without crit", header: `{"alg":"RS256","b64":false}`, payload: `{}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			token := encodeRaw(test.header) + "." + encodeRaw(test.payload) + ".AA"
			_, err := VerifyJWT(context.Background(), JWTVerificationRequest{Token: token}, JWTVerificationOptions{})
			if ErrorCode(err) != CodeInvalidInput {
				t.Fatalf("VerifyJWT() error = %v", err)
			}
		})
	}
}

func TestVerifyJWTRejectsNonCanonicalBase64URL(t *testing.T) {
	t.Parallel()
	const header = "eyJhbGciOiJSUzI1NiJ9"
	tests := []struct {
		name  string
		token string
	}{
		{name: "non-zero payload pad bits", token: header + ".e31.AA"},
		{name: "non-zero signature pad bits", token: header + ".e30.AB"},
		{name: "newline in payload", token: header + ".e3\n0.AA"},
		{name: "padding in signature", token: header + ".e30.AA=="},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := VerifyJWT(context.Background(), JWTVerificationRequest{Token: test.token}, JWTVerificationOptions{})
			if ErrorCode(err) != CodeInvalidInput {
				t.Fatalf("VerifyJWT() error = %v", err)
			}
		})
	}
}

func TestVerifyJWTRejectsNonStringAudienceArrayMembers(t *testing.T) {
	t.Parallel()
	key, token := signedTestJWT(t, "key-audience", map[string]any{
		"aud": []any{"validex", 42},
	})
	encoded, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	result, err := VerifyJWT(context.Background(), JWTVerificationRequest{
		Token: token, PEM: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: encoded})),
		ExpectedAudience: "validex",
	}, JWTVerificationOptions{})
	if err != nil || result.Status != "failed" || result.ClaimsMatched ||
		!slices.Contains(result.Findings, "invalid_audience") {
		t.Fatalf("mixed audience result = %#v, error = %v", result, err)
	}
}

func TestVerifyJWTRefusesCrossOriginJWKSRedirectAndOversizedHeaders(t *testing.T) {
	t.Parallel()
	target := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		_, _ = response.Write([]byte(`{"keys":[]}`))
	}))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		http.Redirect(response, request, target.URL, http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	_, err := VerifyJWT(context.Background(), JWTVerificationRequest{
		Token: "eyJhbGciOiJSUzI1NiJ9.e30.AA", JWKSURL: redirect.URL,
	}, JWTVerificationOptions{})
	if ErrorCode(err) != CodeRequestFailed {
		t.Fatalf("cross-origin redirect error = %v", err)
	}

	headerServer := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.Header().Set("X-Oversized", strings.Repeat("x", maxResponseHeaderBytes+1))
		_, _ = response.Write([]byte(`{"keys":[]}`))
	}))
	defer headerServer.Close()
	_, err = VerifyJWT(context.Background(), JWTVerificationRequest{
		Token: "eyJhbGciOiJSUzI1NiJ9.e30.AA", JWKSURL: headerServer.URL,
	}, JWTVerificationOptions{})
	if ErrorCode(err) != CodeRequestFailed {
		t.Fatalf("oversized response header error = %v", err)
	}
}

func TestVerifyJWTReportsClaimMismatchAndUnsupportedAlgorithm(t *testing.T) {
	t.Parallel()
	key, token := signedTestJWT(t, "key-3", map[string]any{"iss": "actual", "exp": 100})
	encoded, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	result, err := VerifyJWT(context.Background(), JWTVerificationRequest{
		Token: token, PEM: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: encoded})),
		ExpectedIssuer: "expected",
	}, JWTVerificationOptions{Now: func() time.Time { return time.Unix(200, 0) }})
	if err != nil || result.Status != "failed" || !result.SignatureVerified || result.ClaimsMatched {
		t.Fatalf("claim mismatch = %#v, %v", result, err)
	}
	if !slices.Contains(result.Findings, "token_expired") {
		t.Fatalf("expired token findings = %#v", result.Findings)
	}
	encode := func(value any) string {
		data, _ := json.Marshal(value)
		return base64.RawURLEncoding.EncodeToString(data)
	}
	unsupported := encode(map[string]any{"alg": "ES256"}) + "." + encode(map[string]any{}) + ".AA"
	result, err = VerifyJWT(context.Background(), JWTVerificationRequest{Token: unsupported}, JWTVerificationOptions{})
	if err != nil || result.Status != "unsupported" {
		t.Fatalf("unsupported algorithm = %#v, %v", result, err)
	}
}

func TestVerifyJWTRejectsInvalidNumericDates(t *testing.T) {
	t.Parallel()
	key, token := signedTestJWT(t, "key-date", map[string]any{"exp": "tomorrow"})
	encoded, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	result, err := VerifyJWT(context.Background(), JWTVerificationRequest{
		Token: token, PEM: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: encoded})),
	}, JWTVerificationOptions{})
	if err != nil || result.Status != "failed" || result.ClaimsMatched ||
		!slices.Contains(result.Findings, "invalid_numeric_date") {
		t.Fatalf("invalid NumericDate result = %#v, %v", result, err)
	}
}

func TestVerifyJWTAcceptsFractionalNumericDates(t *testing.T) {
	t.Parallel()
	key, token := signedTestJWT(t, "key-date-fraction", map[string]any{
		"nbf": 100.25,
		"exp": 200.75,
	})
	encoded, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	result, err := VerifyJWT(context.Background(), JWTVerificationRequest{
		Token: token, PEM: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: encoded})),
	}, JWTVerificationOptions{Now: func() time.Time { return time.Unix(150, 500_000_000) }})
	if err != nil || result.Status != "verified" || !result.ClaimsMatched {
		t.Fatalf("fractional NumericDate result = %#v, %v", result, err)
	}
}

func TestJWKSAddressPolicyRejectsSpecialUseNetworks(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{
		"100.64.0.1", "169.254.169.254", "192.0.2.1", "198.18.0.1",
		"198.51.100.1", "203.0.113.1", "2001:db8::1", "fc00::1",
		"64:ff9b::a00:1", "64:ff9b:1::a00:1",
		"fec0::1", "2001::1", "2002:0a00:0001::1",
	} {
		if isPublicJWKSAddress(net.ParseIP(raw)) {
			t.Errorf("special-use address %s was allowed", raw)
		}
	}
	if !isPublicJWKSAddress(net.ParseIP("8.8.8.8")) || !isPublicJWKSAddress(net.ParseIP("2606:4700:4700::1111")) {
		t.Fatal("public addresses were rejected")
	}
}

func signedTestJWT(t *testing.T, keyID string, claims map[string]any) (*rsa.PrivateKey, string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	encode := func(value any) string {
		data, marshalErr := json.Marshal(value)
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		return base64.RawURLEncoding.EncodeToString(data)
	}
	signingInput := encode(map[string]any{"alg": "RS256", "kid": keyID}) + "." + encode(claims)
	digest := crypto.SHA256.New()
	_, _ = digest.Write([]byte(signingInput))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest.Sum(nil))
	if err != nil {
		t.Fatal(err)
	}
	return key, signingInput + "." + base64.RawURLEncoding.EncodeToString(signature)
}
