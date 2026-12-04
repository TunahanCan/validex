package perftest

import (
	"errors"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/publicsuffix"
)

const (
	maxCookiesPerJar     = 128
	maxCookieDomains     = 32
	maxCookieBytesPerJar = 32 << 10
)

var errCookieJarBudget = errors.New("performance cookie jar budget exceeded")

// boundedCookieJar adds cumulative limits missing from net/http/cookiejar.
// SetCookies cannot return an error, so Error exposes the sticky limit state
// to the engine immediately after each request.
type boundedCookieJar struct {
	mu      sync.Mutex
	inner   *cookiejar.Jar
	cookies map[string]int
	records map[string]cookieJarSeed
	domains map[string]struct{}
	bytes   int
	err     error
}

type cookieJarSeed struct {
	url    *url.URL
	cookie *http.Cookie
}

func newBoundedCookieJar() (*boundedCookieJar, error) {
	inner, err := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	if err != nil {
		return nil, err
	}
	return &boundedCookieJar{inner: inner, cookies: make(map[string]int), records: make(map[string]cookieJarSeed), domains: make(map[string]struct{})}, nil
}

func (jar *boundedCookieJar) Cookies(target *url.URL) []*http.Cookie {
	return jar.inner.Cookies(target)
}

func (jar *boundedCookieJar) SetCookies(target *url.URL, cookies []*http.Cookie) {
	jar.mu.Lock()
	defer jar.mu.Unlock()
	accepted := make([]*http.Cookie, 0, len(cookies))
	for _, cookie := range cookies {
		if cookie == nil {
			continue
		}
		domain := strings.ToLower(strings.TrimPrefix(cookie.Domain, "."))
		if domain == "" && target != nil {
			domain = strings.ToLower(target.Hostname())
		}
		path := cookie.Path
		if path == "" || path[0] != '/' {
			path = defaultCookiePath(target)
		}
		identity := domain + "\x00" + path + "\x00" + cookie.Name
		oldSize, exists := jar.cookies[identity]
		if cookie.MaxAge < 0 || !cookie.Expires.IsZero() && cookie.Expires.Before(time.Now()) {
			if exists {
				delete(jar.cookies, identity)
				delete(jar.records, identity)
				jar.bytes -= oldSize
			}
			accepted = append(accepted, cookie)
			continue
		}
		size := cookieSize(cookie)
		_, knownDomain := jar.domains[domain]
		newCount := len(jar.cookies)
		if !exists {
			newCount++
		}
		newBytes := jar.bytes - oldSize + size
		if newCount > maxCookiesPerJar || newBytes > maxCookieBytesPerJar || !knownDomain && len(jar.domains) >= maxCookieDomains {
			jar.err = errCookieJarBudget
			continue
		}
		jar.cookies[identity] = size
		seedURL := cloneURL(target)
		seedCookie := *cookie
		jar.records[identity] = cookieJarSeed{url: seedURL, cookie: &seedCookie}
		jar.bytes = newBytes
		jar.domains[domain] = struct{}{}
		accepted = append(accepted, cookie)
	}
	if len(accepted) > 0 {
		jar.inner.SetCookies(target, accepted)
	}
}

func (jar *boundedCookieJar) Seeds() []cookieJarSeed {
	jar.mu.Lock()
	defer jar.mu.Unlock()
	keys := make([]string, 0, len(jar.records))
	for key := range jar.records {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]cookieJarSeed, 0, len(keys))
	for _, key := range keys {
		record := jar.records[key]
		cookie := *record.cookie
		out = append(out, cookieJarSeed{url: cloneURL(record.url), cookie: &cookie})
	}
	return out
}

func cloneURL(value *url.URL) *url.URL {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func defaultCookiePath(target *url.URL) string {
	if target == nil || target.Path == "" || target.Path[0] != '/' {
		return "/"
	}
	lastSlash := strings.LastIndex(target.Path, "/")
	if lastSlash <= 0 {
		return "/"
	}
	return target.Path[:lastSlash]
}

func (jar *boundedCookieJar) Error() error {
	jar.mu.Lock()
	defer jar.mu.Unlock()
	return jar.err
}

func cookieSize(cookie *http.Cookie) int {
	return len(cookie.Name) + len(cookie.Value) + len(cookie.Path) + len(cookie.Domain) + len(cookie.Raw) + 64
}
