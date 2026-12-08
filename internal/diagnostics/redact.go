package diagnostics

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
)

type CryptoInput struct {
	Operation string `json:"operation"` // sha256 | sha512 | hmac-sha256 | hmac-sha512 | base64-encode | base64-decode | base64url-encode | base64url-decode
	Input     string `json:"input"`
	Secret    string `json:"secret,omitempty"`
	Encoding  string `json:"encoding,omitempty"` // hex | base64 (for hash/hmac)
}

type CryptoResult struct {
	OK        bool   `json:"ok"`
	Operation string `json:"operation"`
	Output    string `json:"output"`
	Hex       string `json:"hex,omitempty"`
	Base64    string `json:"base64,omitempty"`
	Error     string `json:"error,omitempty"`
}

// ComputeCrypto runs offline hash, HMAC, and Base64 transforms locally in Go.
func ComputeCrypto(in CryptoInput) CryptoResult {
	op := strings.ToLower(strings.TrimSpace(in.Operation))
	enc := strings.ToLower(strings.TrimSpace(in.Encoding))
	if enc == "" {
		enc = "hex"
	}
	res := CryptoResult{Operation: op}

	switch op {
	case "sha256":
		sum := sha256.Sum256([]byte(in.Input))
		res.Hex = hex.EncodeToString(sum[:])
		res.Base64 = base64.StdEncoding.EncodeToString(sum[:])
		res.Output = pickEncoding(enc, res.Hex, res.Base64)
		res.OK = true
		return res
	case "sha512":
		sum := sha512.Sum512([]byte(in.Input))
		res.Hex = hex.EncodeToString(sum[:])
		res.Base64 = base64.StdEncoding.EncodeToString(sum[:])
		res.Output = pickEncoding(enc, res.Hex, res.Base64)
		res.OK = true
		return res
	case "hmac-sha256":
		if in.Secret == "" {
			res.Error = "HMAC secret is required"
			return res
		}
		mac := hmac.New(sha256.New, []byte(in.Secret))
		_, _ = mac.Write([]byte(in.Input))
		sum := mac.Sum(nil)
		res.Hex = hex.EncodeToString(sum)
		res.Base64 = base64.StdEncoding.EncodeToString(sum)
		res.Output = pickEncoding(enc, res.Hex, res.Base64)
		res.OK = true
		return res
	case "hmac-sha512":
		if in.Secret == "" {
			res.Error = "HMAC secret is required"
			return res
		}
		mac := hmac.New(sha512.New, []byte(in.Secret))
		_, _ = mac.Write([]byte(in.Input))
		sum := mac.Sum(nil)
		res.Hex = hex.EncodeToString(sum)
		res.Base64 = base64.StdEncoding.EncodeToString(sum)
		res.Output = pickEncoding(enc, res.Hex, res.Base64)
		res.OK = true
		return res
	case "base64-encode":
		res.Output = base64.StdEncoding.EncodeToString([]byte(in.Input))
		res.OK = true
		return res
	case "base64-decode":
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(in.Input))
		if err != nil {
			decoded, err = base64.RawStdEncoding.DecodeString(strings.TrimSpace(in.Input))
		}
		if err != nil {
			res.Error = fmt.Sprintf("invalid Base64 input: %v", err)
			return res
		}
		res.Output = string(decoded)
		res.OK = true
		return res
	case "base64url-encode":
		res.Output = base64.RawURLEncoding.EncodeToString([]byte(in.Input))
		res.OK = true
		return res
	case "base64url-decode":
		decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(in.Input))
		if err != nil {
			decoded, err = base64.URLEncoding.DecodeString(strings.TrimSpace(in.Input))
		}
		if err != nil {
			res.Error = fmt.Sprintf("invalid Base64URL input: %v", err)
			return res
		}
		res.Output = string(decoded)
		res.OK = true
		return res
	default:
		res.Error = fmt.Sprintf("unsupported crypto operation %q", op)
		return res
	}
}

func pickEncoding(enc, hexVal, b64Val string) string {
	if enc == "base64" {
		return b64Val
	}
	return hexVal
}

// --- Safe AI Debug Bundle (100% Local Deterministic Redaction) ---

type SafeAIBundleInput struct {
	Title          string `json:"title,omitempty"`
	RawText        string `json:"rawText"`
	MaskTokens     bool   `json:"maskTokens"`
	MaskSecrets    bool   `json:"maskSecrets"`
	MaskPII        bool   `json:"maskPII"`
	MaskIPs        bool   `json:"maskIPs"`
	Locale         string `json:"locale,omitempty"` // "tr" | "en"
	IncludePrompt  bool   `json:"includePrompt"`
}

type RedactionHit struct {
	Category string `json:"category"`
	Count    int    `json:"count"`
}

type SafeAIBundleResult struct {
	OK           bool           `json:"ok"`
	RedactedText string         `json:"redactedText"`
	Markdown     string         `json:"markdown"`
	TotalMasked  int            `json:"totalMasked"`
	Hits         []RedactionHit `json:"hits"`
}

var (
	reAuthHeader      = regexp.MustCompile(`(?im)^(\s*(?:authorization|proxy-authorization|x-api-key|api-key|x-auth-token|x-access-token|cookie|set-cookie)\s*:\s*)(.+)$`)
	reBearerInline    = regexp.MustCompile(`(?i)\b(Bearer|Basic)\s+[A-Za-z0-9._~+/=-]{8,}`)
	reJWT             = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\b`)
	reProviderKey     = regexp.MustCompile(`\b(?:sk-[A-Za-z0-9_-]{16,}|gh[pousr]_[A-Za-z0-9]{20,}|AKIA[0-9A-Z]{16}|xox[baprs]-[A-Za-z0-9-]{10,}|whsec_[A-Za-z0-9_-]{10,}|AIza[0-9A-Za-z_-]{30,})\b`)
	reJSONSecretField = regexp.MustCompile(`(?i)("(?:password|passwd|pwd|secret|api[_-]?key|access[_-]?token|refresh[_-]?token|client[_-]?secret|private[_-]?key|token|cookie|session[_-]?id)"\s*:\s*")([^"]+)(")`)
	reKVSecret        = regexp.MustCompile(`(?i)\b((?:password|passwd|secret|api_key|apikey|access_token|refresh_token|client_secret|token)\s*=\s*)([^\s&;'"]+)`)
	reEmail           = regexp.MustCompile(`\b[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}\b`)
	reCardLike        = regexp.MustCompile(`\b(?:\d[ -]*?){13,19}\b`)
	reIPv4            = regexp.MustCompile(`\b(?:(?:25[0-5]|2[0-4]\d|[01]?\d\d?)\.){3}(?:25[0-5]|2[0-4]\d|[01]?\d\d?)\b`)
)

// BuildSafeAIBundle masks tokens, credentials, and PII locally and formats a
// clean Markdown report safe to paste into any LLM coding assistant.
func BuildSafeAIBundle(in SafeAIBundleInput) SafeAIBundleResult {
	text := in.RawText
	hits := []RedactionHit{}
	total := 0

	apply := func(category string, re *regexp.Regexp, repl func(string) string) {
		count := 0
		text = re.ReplaceAllStringFunc(text, func(match string) string {
			out := repl(match)
			if out != match {
				count++
			}
			return out
		})
		if count > 0 {
			hits = append(hits, RedactionHit{Category: category, Count: count})
			total += count
		}
	}

	if in.MaskTokens {
		apply("auth_headers", reAuthHeader, func(m string) string {
			sub := reAuthHeader.FindStringSubmatch(m)
			if len(sub) < 3 {
				return m
			}
			return sub[1] + "[REDACTED_HEADER]"
		})
		apply("jwt_tokens", reJWT, func(_ string) string { return "[REDACTED_JWT]" })
		apply("bearer_tokens", reBearerInline, func(m string) string {
			sub := reBearerInline.FindStringSubmatch(m)
			if len(sub) < 2 {
				return "[REDACTED_TOKEN]"
			}
			return sub[1] + " [REDACTED_TOKEN]"
		})
	}

	if in.MaskSecrets {
		apply("api_keys", reProviderKey, func(_ string) string { return "[REDACTED_API_KEY]" })
		apply("secret_fields", reJSONSecretField, func(m string) string {
			sub := reJSONSecretField.FindStringSubmatch(m)
			if len(sub) < 4 {
				return m
			}
			return sub[1] + "[REDACTED_SECRET]" + sub[3]
		})
		apply("query_secrets", reKVSecret, func(m string) string {
			sub := reKVSecret.FindStringSubmatch(m)
			if len(sub) < 3 {
				return m
			}
			return sub[1] + "[REDACTED_SECRET]"
		})
	}

	if in.MaskPII {
		apply("emails", reEmail, func(_ string) string { return "[REDACTED_EMAIL]" })
		apply("card_numbers", reCardLike, func(m string) string {
			digits := 0
			for _, r := range m {
				if r >= '0' && r <= '9' {
					digits++
				}
			}
			if digits < 13 || digits > 19 {
				return m
			}
			return "[REDACTED_NUMBER]"
		})
	}

	if in.MaskIPs {
		apply("ip_addresses", reIPv4, func(m string) string {
			if m == "127.0.0.1" || m == "0.0.0.0" {
				return m
			}
			return "[REDACTED_IP]"
		})
	}

	title := strings.TrimSpace(in.Title)
	if title == "" {
		if strings.ToLower(strings.TrimSpace(in.Locale)) == "tr" {
			title = "API Hata İnceleme Paketi"
		} else {
			title = "API Debug Context Bundle"
		}
	}

	var md strings.Builder
	md.WriteString("## " + title + "\n\n")
	if in.IncludePrompt {
		if strings.ToLower(strings.TrimSpace(in.Locale)) == "tr" {
			md.WriteString("Aşağıdaki maskelenmiş API/log çıktısını inceleyip kök nedeni ve somut çözüm adımlarını özetler misin?\n\n")
		} else {
			md.WriteString("Please analyze the redacted API/log trace below and summarize the root cause and concrete fix:\n\n")
		}
	}
	md.WriteString("```text\n")
	md.WriteString(strings.TrimSpace(text))
	md.WriteString("\n```\n")
	if total > 0 {
		if strings.ToLower(strings.TrimSpace(in.Locale)) == "tr" {
			md.WriteString(fmt.Sprintf("\n_Validex tarafından %d hassas alan yerelde maskelendi._\n", total))
		} else {
			md.WriteString(fmt.Sprintf("\n_%d sensitive item(s) redacted locally by Validex._\n", total))
		}
	}

	return SafeAIBundleResult{
		OK:           true,
		RedactedText: text,
		Markdown:     md.String(),
		TotalMasked:  total,
		Hits:         hits,
	}
}
