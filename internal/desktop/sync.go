package desktop

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/voilelab/lunaria/internal/cloudsync"
	"github.com/voilelab/lunaria/internal/cloudsync/dropbox"
	"github.com/voilelab/lunaria/lunavault"
	"github.com/voilelab/lunaria/starter"
)

type syncState struct {
	mu          sync.Mutex
	cancel      context.CancelFunc // 同步中才有值
	done, total int
}

// SyncRequest 是一次同步的參數。Token 只在這次使用，不會保存。
type SyncRequest struct {
	Account  string             `json:"account"`
	Token    string             `json:"token"`
	Choices  []cloudsync.Choice `json:"choices"`
	Approved cloudsync.Deletes  `json:"approved"`
}

// SyncReport 是同步的結果。失敗時 Result 是已完成的部分。
type SyncReport struct {
	Result     *cloudsync.Result `json:"result"`
	Error      string            `json:"error"`
	IsCanceled bool              `json:"isCanceled"`
	NeedsLogin bool              `json:"needsLogin"` // 授權已失效
}

// SyncStatus 是目前的同步狀態。
type SyncStatus struct {
	IsConnected bool       `json:"isConnected"` // 這台裝置同步過
	SyncedAt    *time.Time `json:"syncedAt"`
	Done        int        `json:"done"`
	Total       int        `json:"total"`
}

// Sync 與 Dropbox 雙向同步，完成後才返回。
func (s *Service) Sync(req SyncRequest) (*SyncReport, error) {
	s.mu.RLock()
	v, p := s.vault, s.path
	s.mu.RUnlock()
	if v == nil {
		return nil, ErrNoVault
	}
	pristine, err := starter.Versions()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if !s.sync.begin(cancel) {
		return nil, errors.New("正在同步")
	}
	defer s.sync.end()
	result, err := cloudsync.Sync(ctx, cloudsync.Options{
		Vault: v, VaultPath: p, Remote: dropbox.New(req.Account, req.Token), StateDir: s.opts.ConfigDir,
		IsPristine: func(version lunavault.Version) bool { return pristine[version] },
		Choices:    req.Choices, Approved: req.Approved, Progress: s.sync.progress,
	})
	report := &SyncReport{Result: result}
	switch {
	case err == nil:
	case ctx.Err() != nil:
		report.IsCanceled = true
	default:
		report.Error, report.NeedsLogin = err.Error(), errors.Is(err, cloudsync.ErrUnauthorized)
	}
	return report, nil
}

// SyncStatus 回傳上次同步的時間與目前的進度。
func (s *Service) SyncStatus() (*SyncStatus, error) {
	state, err := cloudsync.LoadState(s.opts.ConfigDir)
	if err != nil {
		return nil, err
	}
	out := &SyncStatus{IsConnected: state.Account != ""}
	if !state.SyncedAt.IsZero() {
		out.SyncedAt = &state.SyncedAt
	}
	s.sync.mu.Lock()
	defer s.sync.mu.Unlock()
	out.Done, out.Total = s.sync.done, s.sync.total
	return out, nil
}

// CancelSync 中止進行中的同步，已完成的部分保留。
func (s *Service) CancelSync() {
	s.sync.mu.Lock()
	defer s.sync.mu.Unlock()
	if s.sync.cancel != nil {
		s.sync.cancel()
	}
}

// ForgetSync 清除這台裝置的同步紀錄，兩邊的檔案都不動。
func (s *Service) ForgetSync() error { return new(cloudsync.State).Save(s.opts.ConfigDir) }

func (y *syncState) begin(cancel context.CancelFunc) bool {
	y.mu.Lock()
	defer y.mu.Unlock()
	if y.cancel != nil {
		return false
	}
	y.cancel, y.done, y.total = cancel, 0, 0
	return true
}

func (y *syncState) end() {
	y.mu.Lock()
	defer y.mu.Unlock()
	y.cancel = nil
}

func (y *syncState) progress(done, total int) {
	y.mu.Lock()
	defer y.mu.Unlock()
	y.done, y.total = done, total
}
