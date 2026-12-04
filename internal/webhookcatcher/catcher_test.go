package webhookcatcher

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVerifyHMACSupportsRawPrefixedAndStripe(t *testing.T) {
	payload := `{"event":"paid","amount":4900}`
	secret := "whsec_test_123"
	rawHex := computeHMACString(payload, secret, "sha256", "hex")

	res := VerifyHMAC(VerifyHMACInput{
		Payload:   payload,
		Secret:    secret,
		Signature: "sha256=" + rawHex,
		Algorithm: "sha256",
		Encoding:  "hex",
	})
	if !res.Valid || res.MatchedFormat != "prefixed" {
		t.Fatalf("expected valid prefixed HMAC, got %+v", res)
	}

	ts := "1733300000"
	stripeSig := computeHMACString(ts+"."+payload, secret, "sha256", "hex")
	stripeRes := VerifyHMAC(VerifyHMACInput{
		Payload:   payload,
		Secret:    secret,
		Signature: "t=" + ts + ",v1=" + stripeSig,
	})
	if !stripeRes.Valid || stripeRes.MatchedFormat != "stripe-v1" {
		t.Fatalf("expected valid Stripe v1 HMAC, got %+v", stripeRes)
	}

	bad := VerifyHMAC(VerifyHMACInput{
		Payload:   payload,
		Secret:    secret,
		Signature: "sha256=deadbeef",
	})
	if bad.Valid {
		t.Fatalf("expected invalid signature to fail")
	}
}

func TestCatcherLifecycleSampleAndReplay(t *testing.T) {
	c := New()
	st, err := c.Start(0)
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer c.Shutdown()

	if !st.Running || st.Port == 0 || !strings.HasPrefix(st.URL, "http://127.0.0.1:") {
		t.Fatalf("unexpected running status: %+v", st)
	}

	ev, err := c.SendSample("stripe", "whsec_demo")
	if err != nil {
		t.Fatalf("SendSample failed: %v", err)
	}
	sig := ev.Headers["Stripe-Signature"][0]
	verified := VerifyHMAC(VerifyHMACInput{
		Payload:   ev.Body,
		Secret:    "whsec_demo",
		Signature: sig,
	})
	if !verified.Valid {
		t.Fatalf("simulated Stripe webhook signature did not verify: %+v", verified)
	}

	// Test concurrent 2x idempotency replay via in-memory transport.
	c.httpClient = &http.Client{
		Transport: replayRT(func(r *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			rec.WriteHeader(http.StatusOK)
			_, _ = rec.WriteString(`{"received":true}`)
			return rec.Result(), nil
		}),
	}
	replay := c.Replay(context.Background(), ReplayInput{
		TargetURL: "http://127.0.0.1:9999/hooks",
		Method:    "POST",
		Headers:   map[string]string{"Stripe-Signature": sig},
		Body:      ev.Body,
		Count:     2,
	})
	if !replay.OK || !replay.IdempotentConsistent || len(replay.Attempts) != 2 {
		t.Fatalf("unexpected replay result: %+v", replay)
	}

	cleared := c.Clear()
	if cleared.TotalCount != 0 || len(cleared.Events) != 0 {
		t.Fatalf("Clear did not reset events: %+v", cleared)
	}
}

type replayRT func(*http.Request) (*http.Response, error)

func (f replayRT) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
