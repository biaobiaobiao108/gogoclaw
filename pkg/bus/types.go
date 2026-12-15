package bus

import "context"

// Author identifies who produced a message without inferring identity from
// message prefixes. Only main_bot output may be delivered to an external
// messaging channel.
type AuthorType string

const (
	AuthorMainBot             AuthorType = "main_bot"
	AuthorInternalBot         AuthorType = "internal_bot"
	AuthorExternalParticipant AuthorType = "external_participant"
	AuthorOperator            AuthorType = "operator"
	AuthorSystem              AuthorType = "system"
)

const DeliveryScopeInternalModel = "internal_model"

// SenderInfo provides structured sender identity information.
type SenderInfo struct {
	Platform    string `json:"platform,omitempty"`     // "telegram", "discord", "slack", ...
	PlatformID  string `json:"platform_id,omitempty"`  // raw platform ID, e.g. "123456"
	CanonicalID string `json:"canonical_id,omitempty"` // "platform:id" format
	Username    string `json:"username,omitempty"`     // username (e.g. @alice)
	DisplayName string `json:"display_name,omitempty"` // display name
}

// InboundContext captures the normalized, platform-agnostic facts about an
// inbound message. This is the source of truth for routing and session
// allocation.
type InboundContext struct {
	Channel string `json:"channel"`
	Account string `json:"account,omitempty"`

	ChatID   string `json:"chat_id"`
	ChatType string `json:"chat_type,omitempty"` // direct / group / channel
	TopicID  string `json:"topic_id,omitempty"`

	SpaceID   string `json:"space_id,omitempty"`
	SpaceType string `json:"space_type,omitempty"` // guild / team / workspace / tenant

	SenderID   string     `json:"sender_id"`
	MessageID  string     `json:"message_id,omitempty"`
	AuthorType AuthorType `json:"author_type,omitempty"`
	AuthorID   string     `json:"author_id,omitempty"`
	// DeliveryScope is internal_model for operator instructions that may enter
	// model context but never become an external channel message.
	DeliveryScope    string   `json:"delivery_scope,omitempty"`
	ToolAllowlist    []string `json:"tool_allowlist,omitempty"`
	ProjectAllowlist []string `json:"project_allowlist,omitempty"`

	Mentioned bool `json:"mentioned,omitempty"`

	ReplyToMessageID string `json:"reply_to_message_id,omitempty"`
	ReplyToSenderID  string `json:"reply_to_sender_id,omitempty"`

	ReplyHandles map[string]string `json:"reply_handles,omitempty"`
	Raw          map[string]string `json:"raw,omitempty"`
}

// InboundAttachment describes a durable user-provided attachment. Path is the
// local path used by the agent for media resolution; URL is the durable
// browser-facing location stored in session history.
type InboundAttachment struct {
	Type        string `json:"type,omitempty"`
	URL         string `json:"url,omitempty"`
	Path        string `json:"path,omitempty"`
	Filename    string `json:"filename,omitempty"`
	ContentType string `json:"content_type,omitempty"`
}

// InboundReceipt identifies a pending SQLite inbox row while the agent
// holds it for steering or cancellation.
type InboundReceipt struct {
	ID          int64
	Store       string
	PersistUser bool
	Release     func()
	Cancel      func(context.Context) (bool, error)
}

type InboundMessage struct {
	Context     InboundContext      `json:"context"`
	Sender      SenderInfo          `json:"sender"`
	Content     string              `json:"content"`
	Media       []string            `json:"media,omitempty"`
	Attachments []InboundAttachment `json:"attachments,omitempty"`
	MediaScope  string              `json:"media_scope,omitempty"` // media lifecycle scope
	SessionKey  string              `json:"session_key"`

	// Claim and Finish connect messages from a durable inbox to the consumer.
	Claim   func(context.Context) (bool, error) `json:"-"`
	Finish  func(context.Context)               `json:"-"`
	Receipt *InboundReceipt                     `json:"-"`

	// Convenience mirrors derived from Context for runtime consumers.
	Channel   string `json:"channel"`
	SenderID  string `json:"sender_id"`
	ChatID    string `json:"chat_id"`
	MessageID string `json:"message_id,omitempty"` // platform message ID
}

// OutboundScope captures the structured session scope associated with an
// outbound turn result without depending on the session package.
type OutboundScope struct {
	Version    int               `json:"version,omitempty"`
	AgentID    string            `json:"agent_id,omitempty"`
	Channel    string            `json:"channel,omitempty"`
	Account    string            `json:"account,omitempty"`
	Dimensions []string          `json:"dimensions,omitempty"`
	Values     map[string]string `json:"values,omitempty"`
}

// ContextUsage describes how much of the model's context window the current
// session consumes, and how far it is from triggering compression.
type ContextUsage struct {
	TaskInputTokens     int `json:"task_input_tokens,omitempty"`
	TaskOutputTokens    int `json:"task_output_tokens,omitempty"`
	SummaryInputTokens  int `json:"summary_input_tokens,omitempty"`
	SummaryOutputTokens int `json:"summary_output_tokens,omitempty"`
	UsedTokens          int `json:"used_tokens"`
	TotalTokens         int `json:"total_tokens"`        // model context window
	HistoryTokens       int `json:"history_tokens"`      // history-message tokens only (what maybeSummarize checks)
	CompressAtTokens    int `json:"compress_at_tokens"`  // hard budget compression threshold (contextWindow - maxTokens)
	SummarizeAtTokens   int `json:"summarize_at_tokens"` // soft summarization trigger (vs history tokens)
	UsedPercent         int `json:"used_percent"`        // 0-100, relative to compressAt
}

// PreserveUsageTotals keeps concurrent background summary accounting intact.
func PreserveUsageTotals(current, previous *ContextUsage) *ContextUsage {
	if current == nil {
		return previous
	}
	copy := *current
	if previous != nil {
		copy.TaskInputTokens = max(copy.TaskInputTokens, previous.TaskInputTokens)
		copy.TaskOutputTokens = max(copy.TaskOutputTokens, previous.TaskOutputTokens)
		copy.SummaryInputTokens = max(copy.SummaryInputTokens, previous.SummaryInputTokens)
		copy.SummaryOutputTokens = max(copy.SummaryOutputTokens, previous.SummaryOutputTokens)
	}
	return &copy
}

// MetadataPlatformDelivery identifies deliveries that need a platform result.
const MetadataPlatformDelivery = "platform_delivery_id"

type OutboundMessage struct {
	// ID is the stable logical delivery ID generated when the message enters
	// the outbound bus. Channel retries must preserve it for platform-level
	// idempotency.
	ID               string         `json:"id,omitempty"`
	Channel          string         `json:"channel"`
	ChatID           string         `json:"chat_id"`
	Context          InboundContext `json:"context"`
	AgentID          string         `json:"agent_id,omitempty"`
	AuthorType       AuthorType     `json:"author_type,omitempty"`
	AuthorID         string         `json:"author_id,omitempty"`
	SessionKey       string         `json:"session_key,omitempty"`
	Scope            *OutboundScope `json:"scope,omitempty"`
	Content          string         `json:"content"`
	ReplyToMessageID string         `json:"reply_to_message_id,omitempty"`
	ContextUsage     *ContextUsage  `json:"context_usage,omitempty"`
}

// MediaPart describes a single media attachment to send.
type MediaPart struct {
	Type        string `json:"type"`                   // "image" | "audio" | "video" | "file"
	Ref         string `json:"ref"`                    // media store ref, e.g. "media://abc123"
	Caption     string `json:"caption,omitempty"`      // optional caption text
	Filename    string `json:"filename,omitempty"`     // original filename hint
	ContentType string `json:"content_type,omitempty"` // MIME type hint
}

// OutboundMediaMessage carries media attachments from Agent to channels via the bus.
type OutboundMediaMessage struct {
	// ID is the stable logical delivery ID generated when the media message
	// enters the outbound bus. Channel retries must preserve it.
	ID         string         `json:"id,omitempty"`
	Channel    string         `json:"channel"`
	ChatID     string         `json:"chat_id"`
	Context    InboundContext `json:"context"`
	AgentID    string         `json:"agent_id,omitempty"`
	SessionKey string         `json:"session_key,omitempty"`
	Scope      *OutboundScope `json:"scope,omitempty"`
	Parts      []MediaPart    `json:"parts"`
}

// AudioChunk represents a chunk of streaming voice data.
type AudioChunk struct {
	SessionID  string `json:"session_id"`
	SpeakerID  string `json:"speaker_id"` // User ID or SSRC
	ChatID     string `json:"chat_id"`    // Where to respond
	Channel    string `json:"channel"`    // Source channel type (e.g. "discord")
	Sequence   uint64 `json:"sequence"`
	Timestamp  uint32 `json:"timestamp"`
	SampleRate int    `json:"sample_rate"`
	Channels   int    `json:"channels"`
	Format     string `json:"format"` // "opus", "pcm", etc
	Data       []byte `json:"data"`
}

// VoiceControl represents state or commands for voice sessions.
type VoiceControl struct {
	SessionID string `json:"session_id"`
	ChatID    string `json:"chat_id"`
	Type      string `json:"type"`   // "state", "command"
	Action    string `json:"action"` // "idle", "listening", "start", "stop", "leave"
}
