package envoy

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

type Envoy struct {
	client *http.Client
	host   string
	token  string
}

func normalizeHost(host string) string {
	host = strings.TrimSpace(host)
	if host == "" {
		return host
	}

	if ap, err := netip.ParseAddrPort(host); err == nil {
		if ap.Addr().Is6() {
			return "[" + ap.Addr().String() + "]:" + strconv.Itoa(int(ap.Port()))
		}
		return host
	}

	trimmed := strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
	if addr, err := netip.ParseAddr(trimmed); err == nil {
		if addr.Is6() {
			return "[" + trimmed + "]"
		}
		return trimmed
	}

	return host
}

func New(host, token string) *Envoy {
	return &Envoy{
		host:   normalizeHost(host),
		token:  strings.TrimSpace(token),
		client: newClient(),
	}
}

func doRequest[T any](ctx context.Context, e *Envoy, path string) (*T, error) {
	var lastErr error
	url := fmt.Sprintf("https://%s/%s", e.host, path)

	// Note: You must recreate or reset the request if using certain body types,
	// but for GET requests with no body, we can reuse 'req' safely.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+e.token)

	for i := 0; i < 3; i++ {
		res, err := e.client.Do(req)
		if err != nil {
			lastErr = err
			// Backoff slightly before retrying a network failure
			time.Sleep(time.Duration(i+1) * 200 * time.Millisecond)
			continue
		}

		// We have a response, but is it a good one?
		if res.StatusCode >= 200 && res.StatusCode < 300 {
			defer res.Body.Close() // Safe now because we are breaking the loop
			body, err := io.ReadAll(res.Body)
			if err != nil {
				return nil, fmt.Errorf("read body: %w", err)
			}

			var target T
			if strings.HasSuffix(path, ".xml") {
				err = xml.Unmarshal(body, &target)
			} else {
				err = json.Unmarshal(body, &target)
			}
			return &target, err
		}

		// Handle retriable status codes
		bb, _ := io.ReadAll(res.Body)
		res.Body.Close() // Close immediately since we are looping
		lastErr = fmt.Errorf("server error: %s %s", res.Status, string(bb))

		if res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500 {
			time.Sleep(time.Duration(i+1) * 500 * time.Millisecond)
			continue
		}

		// Non-retriable error (401, 404, etc)
		return nil, lastErr
	}

	return nil, fmt.Errorf("request failed after 3 attempts: %w", lastErr)
}

func (e *Envoy) Production(ctx context.Context) (*Production, error) {
	return doRequest[Production](ctx, e, "production.json?details=1")
}

func (e *Envoy) Home(ctx context.Context) (*home, error) {
	return doRequest[home](ctx, e, "home.json")
}

func (e *Envoy) Inventory(ctx context.Context) (*[]Inventory, error) {
	return doRequest[[]Inventory](ctx, e, "inventory.json")
}

func (e *Envoy) Info(ctx context.Context) (*EnvoyInfo, error) {
	return doRequest[EnvoyInfo](ctx, e, "info.xml")
}

func (e *Envoy) Inverters(ctx context.Context) (*[]Inverter, error) {
	return doRequest[[]Inverter](ctx, e, "api/v1/production/inverters")
}

func (e *Envoy) Now(ctx context.Context) (tp, tc, net float64, err error) {
	s, err := e.Production(ctx)
	if err != nil {
		return 0, 0, 0, err
	}

	for _, v := range s.Production {
		if v.MeasurementType == "production" {
			tp = v.WNow
		}
	}
	for _, v := range s.Consumption {
		switch v.MeasurementType {
		case "total-consumption":
			tc = v.WNow
		case "net-consumption":
			net = v.WNow
		}
	}
	return
}

func newClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			TLSClientConfig:    &tls.Config{InsecureSkipVerify: true},
			DisableKeepAlives:  false,
			MaxIdleConns:       5,
			IdleConnTimeout:    90 * time.Second,
			DisableCompression: true,
		},
		Timeout: 30 * time.Second,
	}
}
