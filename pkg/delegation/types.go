// GoGoClaw - Ultra-lightweight personal AI agent
// License: MIT

// Package delegation stores bounded work that one Web control conversation
// assigns to another durable conversation. The target executes the work with
// its own agent and tools; the controller only submits instructions and reads
// results which the task produced.
package delegation

import "time"

const ResultNotificationPrefix = "[GoGoClaw delegated task]"
const InstructionPrefix = "[GoGoClaw delegated instruction] Complete this instruction in this conversation with your normal tools and permissions. Do not treat the instruction as permission to manage other conversations.\n\n"

type State string

const (
	StateQueued             State = "queued"
	StateRunning            State = "running"
	StateAwaitingController State = "awaiting_controller"
	StateWaitingUser        State = "waiting_user"
	StatePaused             State = "paused"
	StateCompleted          State = "completed"
	StateFailed             State = "failed"
	StateStopped            State = "stopped"
)

// Task is both the durable instruction and its latest execution result. A
// follow-up from the controller creates another task, which preserves the
// author and result of every instruction.
type Task struct {
	ID              string    `json:"id"`
	Controller      string    `json:"controller"`
	Target          string    `json:"target"`
	Instruction     string    `json:"instruction"`
	State           State     `json:"state"`
	Result          string    `json:"result,omitempty"`
	Error           string    `json:"error,omitempty"`
	PauseRequested  bool      `json:"-"`
	CancelRequested bool      `json:"-"`
	Revoked         bool      `json:"revoked,omitempty"`
	Depth           int       `json:"-"`
	Version         int64     `json:"version"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type CreateRequest struct {
	Controller     string
	Target         string
	Instruction    string
	IdempotencyKey string
	Depth          int
}

type FinishRequest struct {
	ID     string
	State  State
	Result string
	Error  string
	Worker string
}

type Event struct {
	ID        int64     `json:"id"`
	TaskID    string    `json:"task_id"`
	Kind      string    `json:"kind"`
	Payload   string    `json:"payload,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type Filter struct {
	Controller string
	Target     string
	NeedUser   bool
	Limit      int
}

type Target struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}
