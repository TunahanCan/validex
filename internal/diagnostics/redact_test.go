package diagnostics

import (
	"strings"
	"testing"
)

func TestComputeCryptoOperations(t *testing.T) {
	sha := ComputeCrypto(CryptoInput{Operation: "sha256", Input: "validex"})
	if !sha.OK || len(sha.Hex) != 64 || sha.Base64 == "" {
		t.Fatalf("unexpected sha256 result: %+v", sha)
	}

	mac := ComputeCrypto(CryptoInput{Operation: "hmac-sha256", Input: "payload", Secret: "topsecret"})
	if !mac.OK || len(mac.Hex) != 64 {
		t.Fatalf("unexpected hmac-sha256 result: %+v", mac)
	}

	enc := ComputeCrypto(CryptoInput{Operation: "base64-encode", Input: "hello validex"})
	dec := ComputeCrypto(CryptoInput{Operation: "base64-decode", Input: enc.Output})
	if !dec.OK || dec.Output != "hello validex" {
		t.Fatalf("base64 roundtrip failed: enc=%+v dec=%+v", enc, dec)
	}
}

func TestBuildSafeAIBundleRedactsSecretsAndPII(t *testing.T) {
	raw := strings.Join([]string{
		"POST https://api.example.com/v1/orders?token=secret_q_123 HTTP/1.1",
		"Authorization: Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.abc1234567890",
		"X-Api-Key: sk-proj-1234567890abcdefghij",
		`{"email":"alice@corp.test","password":"SuperSecret!99","ip":"10.24.8.15","local":"127.0.0.1"}`,
	}, "\n")

	res := BuildSafeAIBundle(SafeAIBundleInput{
		RawText:       raw,
		MaskTokens:    true,
		MaskSecrets:   true,
		MaskPII:       true,
		MaskIPs:       true,
		Locale:        "tr",
		IncludePrompt: true,
	})
	if !res.OK || res.TotalMasked < 5 {
		t.Fatalf("expected >= 5 redactions, got %+v", res)
	}
	for _, forbidden := range []string{"secret_q_123", "eyJhbGciOiJIUzI1NiJ9", "sk-proj-1234567890", "alice@corp.test", "SuperSecret!99", "10.24.8.15"} {
		if strings.Contains(res.RedactedText, forbidden) {
			t.Fatalf("redacted text leaked %q:\n%s", forbidden, res.RedactedText)
		}
	}
	if !strings.Contains(res.RedactedText, "127.0.0.1") {
		t.Fatalf("expected loopback 127.0.0.1 to be preserved:\n%s", res.RedactedText)
	}
	if !strings.Contains(res.Markdown, "```text") {
		t.Fatalf("expected Markdown code fence:\n%s", res.Markdown)
	}
}
