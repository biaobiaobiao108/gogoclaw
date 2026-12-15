// GoGoClaw - Ultra-lightweight personal AI agent
// License: MIT

package delegation

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
)

var (
	ErrNotFound      = errors.New("delegation task not found")
	ErrForbidden     = errors.New("delegation is not allowed")
	ErrInvalid       = errors.New("invalid delegation request")
	ErrVersion       = errors.New("delegation task changed")
	ErrNotReady      = errors.New("delegation task is not ready")
	ErrTargetPresent = errors.New("target conversation already has running work")
)

type Store interface {
	SetController(context.Context, string) error
	IsController(context.Context, string) (bool, error)
	Attach(context.Context, string, string, string) error
	ListTargets(context.Context, string) ([]Target, error)
	Create(context.Context, Task, string) (Task, bool, error)
	List(context.Context, Filter) ([]Task, error)
	Get(context.Context, string) (Task, error)
	Events(context.Context, string, int64) ([]Event, error)
	Action(context.Context, string, string, int64, string) (Task, error)
	Takeover(context.Context, string, string, int64, string) (Task, error)
	InterruptTarget(context.Context, string, string) error
	Claim(context.Context, string) (*Task, error)
	Finish(context.Context, FinishRequest) (Task, error)
	RecoverRunning(context.Context, string) error
	CancelRequested(context.Context, string) (bool, error)
	Release(context.Context, string, string) error
}

type Service struct{ store Store }

func New(store Store) *Service { return &Service{store: store} }

// ValidateTarget lets the owning application reject remote-channel and
// otherwise non-work conversations before a link is persisted.
type ValidateTarget func(context.Context, string) error

func (s *Service) SetController(ctx context.Context, key string) error {
	if strings.TrimSpace(key) == "" {
		return ErrInvalid
	}
	return s.store.SetController(ctx, key)
}

func (s *Service) CanControl(ctx context.Context, key string) (bool, error) {
	return s.store.IsController(ctx, key)
}

func (s *Service) Create(ctx context.Context, req CreateRequest) (Task, error) {
	req.Controller = strings.TrimSpace(req.Controller)
	req.Target = strings.TrimSpace(req.Target)
	req.Bot = strings.ToLower(strings.TrimSpace(req.Bot))
	req.Instruction = strings.TrimSpace(req.Instruction)
	if req.Controller == "" || req.Instruction == "" {
		return Task{}, ErrInvalid
	}
	if req.IsChannelWork() {
		if !validBotID(req.Bot) || req.Target != "" {
			return Task{}, fmt.Errorf("%w: channel work must name one allowed bot and create an isolated target", ErrInvalid)
		}
		if len(req.AllowedBots) > 0 && !containsFold(req.AllowedBots, req.Bot) {
			return Task{}, ErrForbidden
		}
	} else if req.Target == "" {
		return Task{}, ErrInvalid
	}
	if req.Target != "" && req.Controller == req.Target {
		return Task{}, fmt.Errorf("%w: a conversation cannot control itself", ErrInvalid)
	}
	if !req.IsChannelWork() {
		ok, err := s.store.IsController(ctx, req.Controller)
		if err != nil {
			return Task{}, err
		}
		if !ok {
			return Task{}, ErrForbidden
		}
	}
	now := time.Now().UTC()
	id := newID()
	target := req.Target
	if req.IsChannelWork() {
		// A channel task gets a one-task session owned by its executor. It
		// cannot address an existing conversation or inherit channel history.
		target = "agent:" + req.Bot + ":work:" + id
	}
	task := Task{
		ID: id, Controller: req.Controller, Target: target,
		Bot: req.Bot, OriginSession: strings.TrimSpace(req.OriginSession),
		OriginChannel: strings.TrimSpace(req.OriginChannel), OriginChatID: strings.TrimSpace(req.OriginChatID),
		AllowedBots: cloneStrings(req.AllowedBots), AllowedTools: cloneStrings(req.AllowedTools), AllowedProjects: cloneStrings(req.AllowedProjects),
		Instruction: req.Instruction, State: StateQueued, Version: 1,
		Depth:     req.Depth,
		CreatedAt: now, UpdatedAt: now,
	}
	created, _, err := s.store.Create(ctx, task, strings.TrimSpace(req.IdempotencyKey))
	return created, err
}

func (r CreateRequest) IsChannelWork() bool {
	return strings.TrimSpace(r.OriginChannel) != ""
}

func validBotID(value string) bool {
	if value == "" || len(value) > 64 {
		return false
	}
	for _, r := range value {
		if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

func cloneStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func containsFold(values []string, target string) bool {
	for _, value := range values {
		if strings.EqualFold(strings.TrimSpace(value), target) {
			return true
		}
	}
	return false
}

func (s *Service) List(ctx context.Context, filter Filter) ([]Task, error) {
	if filter.Limit <= 0 || filter.Limit > 100 {
		filter.Limit = 50
	}
	return s.store.List(ctx, filter)
}

func (s *Service) Get(ctx context.Context, id string) (Task, error) {
	return s.store.Get(ctx, id)
}

func (s *Service) Events(ctx context.Context, id string, after int64) ([]Event, error) {
	if _, err := s.store.Get(ctx, id); err != nil {
		return nil, err
	}
	return s.store.Events(ctx, id, after)
}

func (s *Service) Action(ctx context.Context, id, action string, version int64) (Task, error) {
	switch action {
	case "pause", "resume", "cancel", "retry":
	default:
		return Task{}, ErrInvalid
	}
	return s.store.Action(ctx, id, action, version, "user")
}

func (s *Service) CompleteResult(ctx context.Context, id string, version int64) (Task, error) {
	return s.store.Action(ctx, id, "complete", version, "main_bot")
}

// Takeover is triggered by a user message in the target conversation. It
// revokes the controller's link and stops every queued task for that target.
func (s *Service) Takeover(ctx context.Context, controller, target string, version int64) (Task, error) {
	if controller == "" || target == "" || controller == target {
		return Task{}, ErrInvalid
	}
	return s.store.Takeover(ctx, controller, target, version, "user")
}

// InterruptForUser gives a direct user message priority over delegated work in
// the target. The link remains available so the user can resume follow-up
// without granting control again.
func (s *Service) InterruptForUser(ctx context.Context, target string) error {
	if strings.TrimSpace(target) == "" {
		return ErrInvalid
	}
	return s.store.InterruptTarget(ctx, target, "user")
}

func (s *Service) Attach(ctx context.Context, controller, target, label string) error {
	if controller == target {
		return ErrInvalid
	}
	ok, err := s.store.IsController(ctx, controller)
	if err != nil {
		return err
	}
	if !ok {
		return ErrForbidden
	}
	return s.store.Attach(ctx, controller, target, strings.TrimSpace(label))
}

func (s *Service) Targets(ctx context.Context, controller string) ([]Target, error) {
	ok, err := s.store.IsController(ctx, controller)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrForbidden
	}
	return s.store.ListTargets(ctx, controller)
}

// Claim is used by the gateway worker. Claiming changes the durable state
// before execution starts, so a restarted process cannot submit the same
// instruction a second time when the previous outcome is unknown.
func (s *Service) Claim(ctx context.Context, worker string) (*Task, error) {
	return s.store.Claim(ctx, worker)
}

func (s *Service) Finish(ctx context.Context, req FinishRequest) (Task, error) {
	return s.store.Finish(ctx, req)
}

func (s *Service) RecoverRunning(ctx context.Context) error {
	return s.store.RecoverRunning(ctx, "执行已中断；结果尚未确认，不会自动重试。")
}

func (s *Service) CancelRequested(ctx context.Context, id string) (bool, error) {
	return s.store.CancelRequested(ctx, id)
}

func (s *Service) Release(ctx context.Context, id, worker string) error {
	return s.store.Release(ctx, id, worker)
}

func newID() string {
	var value [12]byte
	if _, err := rand.Read(value[:]); err == nil {
		return "task_" + hex.EncodeToString(value[:])
	}
	return fmt.Sprintf("task_%d", time.Now().UnixNano())
}
