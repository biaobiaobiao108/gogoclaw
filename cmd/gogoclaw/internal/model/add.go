package model

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/biaobiaobiao108/gogoclaw/cmd/gogoclaw/internal"
	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
)

const defaultAliasName = "custom-prefer"

func newAddCommand() *cobra.Command {
	var (
		apiBase   string
		apiKey    string
		modelID   string
		alias     string
		modelType string
	)

	cmd := &cobra.Command{
		Use:   "add",
		Short: "Add a model from an OpenAI-compatible endpoint",
		Long: `Add a model entry from an OpenAI-compatible endpoint and set it as the default.
When --model is omitted, the endpoint's model list is printed and the command
exits without reading from a terminal. Re-run with --model and the chosen id.`,
		Example: `  gogoclaw model add -b https://api.openai.com/v1 -k sk-... -m gpt-4o
  gogoclaw model add -b http://localhost:8000/v1 -k dummy -m my-model -n local`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runAdd(addOptions{
				apiBase:   strings.TrimSpace(apiBase),
				apiKey:    strings.TrimSpace(apiKey),
				modelID:   strings.TrimSpace(modelID),
				alias:     strings.TrimSpace(alias),
				modelType: strings.TrimSpace(modelType),
				stdout:    cmd.OutOrStdout(),
			})
		},
	}

	cmd.Flags().StringVarP(&apiBase, "api-base", "b", "",
		"API base URL (required), e.g. https://api.openai.com/v1")
	cmd.Flags().StringVarP(&apiKey, "api-key", "k", "", "API key (required)")
	cmd.Flags().StringVarP(&modelID, "model", "m", "",
		"Model id to save; when omitted, available models are listed and the command exits")
	cmd.Flags().StringVarP(&alias, "name", "n", defaultAliasName,
		"Local alias written to model_list and used as the default model name")
	cmd.Flags().StringVar(&modelType, "type", "openai-compatible",
		"Endpoint type (only 'openai-compatible' is supported today)")
	_ = cmd.MarkFlagRequired("api-base")
	_ = cmd.MarkFlagRequired("api-key")

	return cmd
}

type addOptions struct {
	apiBase   string
	apiKey    string
	modelID   string
	alias     string
	modelType string
	stdout    io.Writer
}

func runAdd(opt addOptions) error {
	if opt.modelType != "" && opt.modelType != "openai-compatible" {
		return fmt.Errorf("unsupported --type %q (only 'openai-compatible' is supported)", opt.modelType)
	}
	if opt.alias == "" {
		opt.alias = defaultAliasName
	}

	selected := opt.modelID
	if selected == "" {
		entries, err := fetchOpenAIModels(opt.apiBase, opt.apiKey)
		if err != nil {
			return fmt.Errorf("fetch models: %w", err)
		}
		if len(entries) == 0 {
			return fmt.Errorf("no models returned by %s", opt.apiBase)
		}
		ids := make([]string, 0, len(entries))
		for _, entry := range entries {
			ids = append(ids, entry.ID)
		}
		fmt.Fprintf(opt.stdout, "Available models: %s\n", strings.Join(ids, ", "))
		return fmt.Errorf("--model is required; choose one of the available model ids")
	}

	return upsertModelDefault(opt.apiBase, opt.apiKey, opt.alias, selected, opt.stdout)
}

func upsertModelDefault(apiBase, apiKey, alias, modelID string, stdout io.Writer) error {
	configPath := internal.GetConfigPath()
	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	secureKeys := config.SimpleSecureStrings(apiKey)

	found := false
	for _, m := range cfg.ModelList {
		if m == nil {
			continue
		}
		if m.ModelName == alias {
			m.Model = modelID
			m.APIBase = apiBase
			m.APIKeys = secureKeys
			m.Enabled = true
			found = true
			break
		}
	}
	if !found {
		cfg.ModelList = append(cfg.ModelList, &config.ModelConfig{
			ModelName: alias,
			Model:     modelID,
			APIBase:   apiBase,
			APIKeys:   secureKeys,
			Enabled:   true,
		})
	}

	cfg.Agents.Defaults.ModelName = alias

	if err := config.SaveConfig(configPath, cfg); err != nil {
		return fmt.Errorf("failed to save config: %w", err)
	}

	fmt.Fprintf(stdout, "✓ Saved model '%s' (%s) and set as default.\n", alias, modelID)
	return nil
}
