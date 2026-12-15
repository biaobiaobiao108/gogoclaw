package cron

import (
	"context"
	"database/sql"
	"log"
	"sync"

	"github.com/adhocore/gronx"

	"github.com/biaobiaobiao108/gogoclaw/pkg/memory"
)

type CronSchedule struct {
	Kind    string `json:"kind"`
	AtMS    *int64 `json:"atMs,omitempty"`
	EveryMS *int64 `json:"everyMs,omitempty"`
	Expr    string `json:"expr,omitempty"`
	TZ      string `json:"tz,omitempty"`
}

const MaxScheduleIntervalSeconds int64 = 100 * 365 * 24 * 60 * 60
const MaxScheduleIntervalMS int64 = MaxScheduleIntervalSeconds * 1000
const schedulePastGraceMS int64 = 1000

type CronPayload struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
	Command string `json:"command,omitempty"`
	Channel string `json:"channel,omitempty"`
	To      string `json:"to,omitempty"`
}

type CronJobState struct {
	NextRunAtMS *int64 `json:"nextRunAtMs,omitempty"`
	LastRunAtMS *int64 `json:"lastRunAtMs,omitempty"`
	LastStatus  string `json:"lastStatus,omitempty"`
	LastError   string `json:"lastError,omitempty"`
}

type CronJob struct {
	ID             string       `json:"id"`
	Name           string       `json:"name"`
	Enabled        bool         `json:"enabled"`
	Schedule       CronSchedule `json:"schedule"`
	Payload        CronPayload  `json:"payload"`
	State          CronJobState `json:"state"`
	CreatedAtMS    int64        `json:"createdAtMs"`
	UpdatedAtMS    int64        `json:"updatedAtMs"`
	DeleteAfterRun bool         `json:"deleteAfterRun"`
}

type CronStore struct {
	Version int       `json:"version"`
	Jobs    []CronJob `json:"jobs"`
}

type JobHandler func(job *CronJob) (string, error)

// Bound concurrent work so a burst of due jobs cannot exhaust the instance.
const maxConcurrentJobs = 4

type CronService struct {
	storePath    string
	db           *memory.SQLiteStore
	dbPath       string
	tx           *sql.Tx
	store        *CronStore
	onJob        JobHandler
	onJobContext func(context.Context, *CronJob) (string, error)
	ctx          context.Context
	cancel       context.CancelFunc
	lifecycle    sync.Mutex
	workers      sync.WaitGroup
	inFlight     map[string]bool
	mu           sync.RWMutex
	running      bool
	stopChan     chan struct{}
	wakeChan     chan struct{}
	gronx        *gronx.Gronx
}

func NewCronService(storePath string, onJob JobHandler) *CronService {
	cs := &CronService{
		storePath: storePath,
		store:     &CronStore{Version: 1, Jobs: []CronJob{}},
		onJob:     onJob,
		gronx:     gronx.New(),
		wakeChan:  make(chan struct{}, 1),
	}
	// Initialize and load store on creation
	if err := cs.loadStore(); err != nil {
		log.Printf("[cron] failed to load store: %v", err)
	}
	return cs
}
