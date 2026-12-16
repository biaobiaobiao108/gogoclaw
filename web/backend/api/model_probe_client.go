package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
	"github.com/biaobiaobiao108/gogoclaw/pkg/utils"
)

const modelConnectivityTestTimeout = 10 * time.Second

type modelProbeProxyTransport struct {
	next *http.Transport
}

func (t *modelProbeProxyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	utils.AllowConfiguredProxyFirstHop(req, t.next)
	return t.next.RoundTrip(req)
}

func newSafeModelProbeClient(m *config.ModelConfig, timeout time.Duration) (*http.Client, error) {
	apiBase := modelProbeAPIBase(m)
	client, err := utils.CreateSafeHTTPClient(utils.SafeHTTPClientOptions{
		ProxyURL: m.Proxy,
		Timeout:  timeout,
		AllowPrivateHosts: func() bool {
			return hasLocalAPIBase(apiBase)
		},
		MaxRedirects: 3,
	})
	if err != nil {
		return nil, err
	}
	if transport, ok := client.Transport.(*http.Transport); ok {
		client.Transport = &modelProbeProxyTransport{next: transport}
	}
	return client, nil
}

func probeConfiguredModel(ctx context.Context, m *config.ModelConfig, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = modelConnectivityTestTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	client, err := newSafeModelProbeClient(m, timeout)
	if err != nil {
		return fmt.Errorf("creating model probe client: %w", err)
	}
	probeConfig := *m
	probeConfig.APIBase = modelProbeAPIBase(m)
	return probeProviderModelFunc(ctx, &probeConfig, client)
}
