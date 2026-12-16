package providers

import (
	"context"
	"fmt"
	"net/http"

	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
)

// ModelProbeProvider is implemented by providers that can verify endpoint
// reachability, credentials, and model availability without generating output.
type ModelProbeProvider interface {
	ProbeModel(ctx context.Context, model string, client *http.Client) error
}

// ProbeModel resolves the configured provider and delegates to its native
// connectivity check. The supplied client controls proxy, TLS, timeout, and
// private-network policy.
func ProbeModel(ctx context.Context, cfg *config.ModelConfig, client *http.Client) error {
	provider, modelID, err := CreateProviderFromConfig(cfg)
	if err != nil {
		return err
	}
	prober, ok := provider.(ModelProbeProvider)
	if !ok {
		return fmt.Errorf("provider %q does not support connectivity tests", NormalizeProvider(modelProtocolForConfig(cfg)))
	}
	return prober.ProbeModel(ctx, modelID, client)
}

func modelProtocolForConfig(cfg *config.ModelConfig) string {
	if cfg == nil {
		return ""
	}
	protocol, _ := ExtractProtocol(cfg)
	return protocol
}

func (p *toolSchemaTransformProvider) ProbeModel(
	ctx context.Context,
	model string,
	client *http.Client,
) error {
	prober, ok := p.delegate.(ModelProbeProvider)
	if !ok {
		return fmt.Errorf("provider does not support connectivity tests")
	}
	return prober.ProbeModel(ctx, model, client)
}
