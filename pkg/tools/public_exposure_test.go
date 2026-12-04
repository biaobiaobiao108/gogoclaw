package tools

import (
	"testing"

	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
)

func TestPublicExposureApprovalReason(t *testing.T) {
	tests := []struct {
		tool string
		args map[string]any
		want bool
	}{
		{tool: "exec", args: map[string]any{"command": "pwd"}, want: true},
		{tool: "write_file", args: map[string]any{"path": "note.md"}, want: true},
		{tool: "install_skill", want: true},
		{tool: "mcp_unknown", want: true},
		{tool: "read_file", want: false},
		{tool: "search_files", want: false},
		{tool: "extract_document", want: false},
		{tool: "web_search", want: false},
		{tool: "message", want: true},
		{tool: "send_tts", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.tool, func(t *testing.T) {
			got := PublicExposureApprovalReason(tt.tool, tt.args)
			if (got != "") != tt.want {
				t.Fatalf("PublicExposureApprovalReason(%q) = %q, want required=%v", tt.tool, got, tt.want)
			}
		})
	}
}

func TestStaticApprovalPolicy_YoloMatrix(t *testing.T) {
	tests := []struct {
		name       string
		policy     config.ApprovalConfig
		public     bool
		tool       string
		args       map[string]any
		want       bool
		wantSource string
	}{
		{
			name:       "internal default",
			tool:       "exec",
			args:       map[string]any{"command": "pwd"},
			wantSource: "default",
		},
		{
			name:       "explicit approval",
			policy:     config.ApprovalConfig{Enabled: true, Tools: []string{"exec"}},
			tool:       "exec",
			args:       map[string]any{"command": "pwd"},
			want:       true,
			wantSource: "approval",
		},
		{
			name:       "public exposure guard",
			public:     true,
			tool:       "exec",
			args:       map[string]any{"command": "pwd"},
			want:       true,
			wantSource: "public",
		},
		{
			name:       "yolo overrides approval and public",
			policy:     config.ApprovalConfig{Enabled: true, Tools: []string{"*"}, YOLO: true},
			public:     true,
			tool:       "exec",
			args:       map[string]any{"command": "pwd"},
			wantSource: "yolo",
		},
		{
			name:       "read tool remains unapproved",
			public:     true,
			tool:       "read_file",
			args:       map[string]any{"path": "README.md"},
			wantSource: "default",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, source, _ := StaticApprovalPolicy(tt.policy, tt.public, tt.tool, tt.args)
			if got != tt.want || source != tt.wantSource {
				t.Fatalf(
					"StaticApprovalPolicy() = required=%v source=%q, want required=%v source=%q",
					got,
					source,
					tt.want,
					tt.wantSource,
				)
			}
		})
	}
}
