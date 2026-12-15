// GoGoClaw - Ultra-lightweight personal AI agent

package agent

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/bus"
	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
	"github.com/biaobiaobiao108/gogoclaw/pkg/tools"
)

// Control signals - returned from Pipeline methods to drive runTurn's coordinator loop

type Control int

const (
	// ControlContinue tells the coordinator to jump back to the top of the turn loop
	// (equivalent to the original "goto turnLoop").
	ControlContinue Control = iota
	// ControlBreak tells the coordinator to exit the turn loop and proceed to Finalize.
	ControlBreak
	// ControlToolLoop tells the coordinator to execute the tool loop.
	ControlToolLoop
)

// ToolControl signals returned from ExecuteTools to drive tool loop iteration.
type ToolControl int

const (
	// ToolControlContinue tells the tool loop to jump to the next iteration
	// (pendingMessages arrived, SubTurn results, etc.).
	ToolControlContinue ToolControl = iota
	// ToolControlBreak tells the tool loop to exit and return to the coordinator.
	ToolControlBreak
	// ToolControlFinalize tells the coordinator that all tool responses were
	// handled and the turn should finalize without another LLM call.
	ToolControlFinalize
)

// turnResult - returned from runTurn

type turnResult struct {
	responseID        string
	finalContent      string
	modelName         string
	status            TurnEndStatus
	followUps         []bus.InboundMessage
	responsePublished bool
}

// ActiveTurnInfo - public info about an active turn

type ActiveTurnInfo struct {
	TurnID       string
	ReplyTurnID  string
	AgentID      string
	SessionKey   string
	Channel      string
	ChatID       string
	UserMessage  string
	Phase        TurnPhase
	Iteration    int
	StartedAt    time.Time
	Depth        int
	ParentTurnID string
	ChildTurnIDs []string
	Plan         []planStep
	Activities   []session.TurnActivity
	PhaseHistory []TurnPhaseTransition
}

// TurnCompletionInfo is the latest durable terminal state for a conversation.
type TurnCompletionInfo struct {
	TurnID    string        `json:"turn_id"`
	Status    string        `json:"status"`
	EndReason TurnEndReason `json:"end_reason"`
}

// turnExecution - mutable state that persists across turn loop iterations

type turnExecution struct {
	// Core message state (accumulates throughout the turn)
	messages         []providers.Message // built from ContextBuilder, grows per-iteration
	pendingMessages  []providers.Message // steering/SubTurn messages awaiting injection
	history          []providers.Message // from ContextManager.Assemble
	summary          string
	currentTurnStart int

	// Turn output
	finalContent string
	executionErr error

	// Iteration tracking
	iteration int

	// Per-iteration state set by Pipeline.PreLLM
	activeCandidates  []providers.FallbackCandidate
	activeModel       string
	activeModelConfig *config.ModelConfig
	activeProvider    providers.LLMProvider
	usedLight         bool

	// LLM call per-iteration state
	response            *providers.LLMResponse
	normalizedResponse  providers.NormalizedResponse
	normalizedToolCalls []providers.ToolCall
	allResponsesHandled bool
	interimPublished    bool
	interimQueued       bool
	streamingPublisher  *streamingChunkPublisher
	streamingDelivery   *session.TurnDelivery
	streamingFallback   bool
	suppressReasoning   bool
	callMessages        []providers.Message
	providerToolDefs    []providers.ToolDefinition
	llmModel            string
	llmModelName        string
	llmOpts             map[string]any
	thinkingLevel       string
	gracefulTerminal    bool
	useNativeSearch     bool
	ownedProviders      []providers.LLMProvider

	// Abort signaling for coordinator (set by Pipeline methods)
	abortedByHardAbort bool // true when hard abort triggered during LLM/tools
	abortedByHook      bool // true when HookActionAbortTurn triggered
}

func (exec *turnExecution) closeOwnedProviders() {
	if exec == nil {
		return
	}
	closeUniqueStatefulProviders(exec.ownedProviders...)
	exec.ownedProviders = nil
}

// newTurnExecution creates a turnExecution initialized from turnState and options.
func newTurnExecution(
	agent *AgentInstance,
	opts processOptions,
	history []providers.Message,
	summary string,
	messages []providers.Message,
) *turnExecution {
	return &turnExecution{
		history:          history,
		summary:          summary,
		messages:         messages,
		pendingMessages:  append([]providers.Message(nil), opts.InitialSteeringMessages...),
		currentTurnStart: len(messages),
		iteration:        0,
		thinkingLevel:    strings.TrimSpace(opts.ThinkingLevel),
	}
}

// turnState - the full state for a turn, constructed once per turn

type turnState struct {
	mu                 sync.RWMutex
	pendingReceipt     *bus.InboundReceipt
	pendingStop        atomic.Bool
	pendingReplacement atomic.Pointer[turnState]

	agent   *AgentInstance
	tools   *tools.ToolRegistry
	opts    processOptions
	profile config.EffectiveTurnProfile
	scope   turnEventScope
	budget  TurnBudget

	turnID           string
	agentID          string
	sessionKey       string
	originAgentID    string
	originSessionKey string
	activeSkills     []string
	turnCtx          *TurnContext
	progress         turnProgress

	channel       string
	chatID        string
	workspace     string
	userMessage   string
	media         []string
	steeringMedia []string

	lifecycle    *turnLifecycle
	iteration    int
	startedAt    time.Time
	finalContent string

	followUps []bus.InboundMessage

	gracefulInterrupt     bool
	gracefulInterruptHint string
	gracefulTerminalUsed  bool
	hardAbort             bool
	providerCancel        context.CancelFunc
	turnCancel            context.CancelFunc

	persistedMessages []providers.Message

	// SubTurn support (from HEAD)
	depth                int                  // SubTurn depth (0 for root turn)
	parentTurnID         string               // Parent turn ID (empty for root turn)
	childTurnIDs         []string             // Child turn IDs
	deliveries           *asyncDeliveryQueue  // Unified queue for async SubTurn/tool results
	concurrencySem       chan struct{}        // Semaphore for limiting concurrent SubTurns
	isFinished           atomic.Bool          // Whether this turn has finished
	session              session.SessionStore // Session store reference
	initialHistoryLength int                  // Snapshot of history length at turn start

	// Additional SubTurn fields
	ctx               context.Context    // Context for this turn
	cancelFunc        context.CancelFunc // Cancel function for this turn's context
	critical          bool               // Whether this SubTurn should continue after parent ends
	parentTurnState   *turnState         // Reference to parent turnState
	parentEnded       atomic.Bool        // Whether parent has ended
	closeOnce         sync.Once          // Ensures finishedChan is closed once
	finishOnce        sync.Once          // Ensures the full finish sequence runs once
	finishedChan      chan struct{}      // Closed when turn finishes
	maxContextRunes   int                // Optional soft rune limit for SubTurns
	deferredFollowUps []asyncDelivery    // Async results that arrived after the turn stopped consuming
	followUpsFlushed  bool               // True once runTurn has handed deferred results back to the bus

	// Token budget tracking
	tokenBudget      *atomic.Int64 // Shared token budget counter
	lastFinishReason string        // Last LLM finish_reason
	usage            providers.UsageInfo
	summaryUsage     providers.UsageInfo
	requestUsage     *bus.ContextUsage
	lastUsage        *providers.UsageInfo // Last LLM usage info
	usageSessionKey  string               // Session bucket that owns this turn's budget

	// Back-reference to the owning AgentLoop (set for SubTurns only, used for hard abort cascade)
	al *AgentLoop
}

func (ts *turnState) toolRegistry() *tools.ToolRegistry {
	if ts.tools != nil {
		return ts.tools
	}
	return ts.agent.Tools
}

// turnState constructors and active turn management

func newTurnState(agent *AgentInstance, opts processOptions, scope turnEventScope) *turnState {
	ts := &turnState{
		agent:            agent,
		opts:             opts,
		profile:          opts.TurnProfile,
		scope:            scope,
		turnID:           scope.turnID,
		agentID:          agent.ID,
		sessionKey:       opts.Dispatch.SessionKey,
		originAgentID:    agent.ID,
		originSessionKey: opts.Dispatch.SessionKey,
		activeSkills:     activeSkillNames(agent, opts),
		turnCtx:          cloneTurnContext(scope.context),
		channel:          opts.Dispatch.Channel(),
		chatID:           opts.Dispatch.ChatID(),
		workspace:        agent.Workspace,
		userMessage:      opts.Dispatch.UserMessage,
		media:            append([]string(nil), opts.Dispatch.Media...),
		lifecycle:        newTurnLifecycle(),
		startedAt:        time.Now(),
		budget:           defaultTurnBudget(agent.MaxIterations),
		deliveries:       newAsyncDeliveryQueue(defaultAsyncDeliveryCapacity),
	}

	// Bind session store and capture initial history length for rollback logic
	if agent != nil && agent.Sessions != nil {
		ts.session = agent.Sessions
		history := agent.Sessions.GetHistory(opts.Dispatch.SessionKey)
		ts.initialHistoryLength = len(history)
	}
	if len(opts.ToolAllowlist) > 0 && agent != nil && agent.Tools != nil {
		allowed := make(map[string]struct{}, len(opts.ToolAllowlist))
		for _, name := range opts.ToolAllowlist {
			allowed[strings.ToLower(strings.TrimSpace(name))] = struct{}{}
		}
		filtered := agent.Tools.Clone()
		for _, name := range filtered.List() {
			if _, ok := allowed[strings.ToLower(strings.TrimSpace(name))]; !ok {
				filtered.Unregister(name)
			}
		}
		ts.tools = filtered
	}

	return ts
}
