package cloudsync

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/voilelab/lunaria/lunavault"
)

const (
	// freeDeletes 是任一邊不必詢問就能刪除的檔案數。
	freeDeletes = 20
	saveEvery   = 20
	// maxBusy 是連續計算的上限。網頁版只有一個執行緒，要讓出時間給畫面。
	maxBusy = 10 * time.Millisecond
)

// Options 是一次同步的設定。
type Options struct {
	Vault     *lunavault.Vault
	VaultPath string
	Remote    Remote
	StateDir  string // 放同步紀錄的資料夾
	// IsPristine 判斷內容是否為未修改的內建檔案。
	IsPristine func(lunavault.Version) bool
	Choices    []Choice // 使用者對衝突的選擇
	Approved   Deletes  // 使用者同意刪除的數量
	Progress   func(done, total int)
}

// Deletes 是要刪除的檔案數。
type Deletes struct {
	Local  int `json:"local"`
	Remote int `json:"remote"`
}

func (d Deletes) allowed(approved Deletes) bool {
	return d.Local <= max(freeDeletes, approved.Local) && d.Remote <= max(freeDeletes, approved.Remote)
}

// Conflict 是兩邊都改過的檔案，選擇之前兩邊都維持原狀。
type Conflict struct {
	Path   string `json:"path"`
	Local  string `json:"local"` // 內容雜湊
	Remote string `json:"remote"`
}

// Choice 是使用者對一個衝突的選擇。
type Choice struct {
	Conflict
	KeepLocal bool `json:"keepLocal"`
}

// Problem 是無法同步的檔案，不影響其他檔案。
type Problem struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

// Result 是同步的結果。
type Result struct {
	Uploaded   int        `json:"uploaded"`
	Downloaded int        `json:"downloaded"`
	Deleted    Deletes    `json:"deleted"`
	Postponed  int        `json:"postponed"` // 同步途中又有變動，留到下次
	Conflicts  []Conflict `json:"conflicts"`
	Problems   []Problem  `json:"problems"`
	// NeedsApproval 有值時還沒動任何檔案，需以 Options.Approved 同意後重新同步。
	NeedsApproval *Deletes `json:"needsApproval"`
}

type run struct {
	Options
	state  *State
	result *Result
}

// Sync 執行一次雙向同步。中止時仍回傳已完成的部分，可以直接重跑。
func Sync(ctx context.Context, o Options) (*Result, error) {
	r := &run{Options: o, result: &Result{Conflicts: []Conflict{}, Problems: []Problem{}}}
	changes, err := r.prepare(ctx)
	if err != nil || r.result.NeedsApproval != nil {
		return r.result, err
	}
	if err = r.apply(ctx, changes); err == nil {
		r.state.SyncedAt = time.Now()
	}
	err = errors.Join(err, r.state.Save(o.StateDir))
	if r.result.Downloaded+r.result.Deleted.Local > 0 {
		err = errors.Join(err, o.Vault.Rescan())
	}
	return r.result, err
}

// prepare 比對兩邊並決定要做的事，不更動任何檔案。
func (r *run) prepare(ctx context.Context) ([]change, error) {
	state, err := LoadState(r.StateDir)
	if err != nil {
		return nil, fmt.Errorf("無法讀取同步紀錄：%w", err)
	}
	r.state = state
	listed, err := r.Remote.List(ctx)
	if err != nil {
		return nil, err
	}
	skip := map[string]bool{}
	files := listed[:0:0]
	for _, f := range listed {
		if lunavault.IsSynced(f.Path) {
			files = append(files, f)
		}
	}
	remote, problems := group(files, func(f File) string { return f.Path }, skip)
	r.result.Problems = append(r.result.Problems, problems...)
	local, err := r.scan(ctx, skip)
	if err != nil {
		return nil, err
	}
	if account := r.Remote.Account(); state.Account != account || state.Vault != r.VaultPath || state.Files == nil {
		r.state = r.join(account, local, len(remote) > 0)
	}
	changes := plan(r.state.Files, local, remote, skip, r.Choices)
	var d Deletes
	for _, c := range changes {
		switch c.action {
		case actionTrashLocal:
			d.Local++
		case actionDeleteRemote:
			d.Remote++
		}
	}
	if !d.allowed(r.Approved) {
		r.result.NeedsApproval = &d
		return nil, nil
	}
	return changes, r.state.Save(r.StateDir)
}

// scan 讀取本機檔案。無法讀取的排除，不能當成已刪除。
func (r *run) scan(ctx context.Context, skip map[string]bool) (map[string]localFile, error) {
	paths, err := r.Vault.Files()
	if err != nil {
		return nil, fmt.Errorf("無法列出 Vault 的檔案：%w", err)
	}
	local, problems := group(paths, func(p string) string { return p }, skip)
	r.result.Problems = append(r.result.Problems, problems...)
	out := make(map[string]localFile, len(local))
	rested := time.Now()
	for k, p := range local {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if time.Since(rested) > maxBusy {
			time.Sleep(time.Millisecond)
			rested = time.Now()
		}
		data, version, err := r.Vault.ReadFile(p)
		if err != nil {
			skip[k] = true
			r.problem(p, err)
			continue
		}
		out[k] = localFile{p, version, r.Remote.Hash(data)}
	}
	return out, nil
}

// join 建立新裝置的紀錄。雲端已有資料時，未修改的內建檔案視為同步過，以雲端的修改與刪除為準。
func (r *run) join(account string, local map[string]localFile, hasRemote bool) *State {
	s := &State{Account: account, Vault: r.VaultPath, Files: map[string]string{}}
	if hasRemote && r.IsPristine != nil {
		for k, f := range local {
			if r.IsPristine(f.version) {
				s.Files[k] = f.hash
			}
		}
	}
	return s
}

func (r *run) apply(ctx context.Context, changes []change) error {
	for i, c := range changes {
		if r.Progress != nil {
			r.Progress(i, len(changes))
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := r.do(ctx, c); err != nil {
			return err
		}
		if i%saveEvery == saveEvery-1 {
			if err := r.state.Save(r.StateDir); err != nil {
				return err
			}
		}
	}
	if r.Progress != nil {
		r.Progress(len(changes), len(changes))
	}
	return nil
}

// do 執行一項變更。只影響單一檔案的問題記在結果，其餘錯誤中止同步。
func (r *run) do(ctx context.Context, c change) error {
	var err error
	var isLocal bool // 錯誤來自本機檔案
	switch c.action {
	case actionConflict:
		r.result.Conflicts = append(r.result.Conflicts, c.conflict())
	case actionDownload:
		isLocal, err = r.download(ctx, c)
	case actionUpload:
		isLocal, err = r.upload(ctx, c)
	case actionTrashLocal:
		isLocal = true
		if err = r.Vault.TrashFile(c.local.path, c.local.version); err == nil {
			delete(r.state.Files, c.key)
			r.result.Deleted.Local++
		}
	case actionDeleteRemote:
		if err = r.Remote.Delete(ctx, c.remote); err == nil {
			delete(r.state.Files, c.key)
			r.result.Deleted.Remote++
		}
	}
	switch {
	case err == nil:
	case errors.Is(err, ErrChanged), isLocal && isMoved(err):
		r.result.Postponed++
	case isLocal, errors.Is(err, ErrRejected):
		r.problem(c.path(), err)
	default:
		return err
	}
	return nil
}

// isMoved 判斷本機檔案是否在比對後又有變動。
func isMoved(err error) bool {
	return errors.Is(err, lunavault.ErrConflict) || errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrExist)
}

func (r *run) download(ctx context.Context, c change) (isLocal bool, err error) {
	data, err := r.Remote.Download(ctx, c.remote)
	if err != nil {
		return false, err
	}
	if r.Remote.Hash(data) != c.remote.Hash { // 列出後又被改過，或傳輸不完整
		return false, ErrChanged
	}
	if c.local.path == "" {
		err = r.Vault.CreateFile(c.remote.Path, data)
	} else {
		err = r.Vault.ReplaceFile(c.local.path, c.local.version, data, c.backup)
	}
	if err != nil {
		return true, err
	}
	r.state.Files[c.key] = c.remote.Hash
	r.result.Downloaded++
	return false, nil
}

func (r *run) upload(ctx context.Context, c change) (isLocal bool, err error) {
	data, version, err := r.Vault.ReadFile(c.local.path)
	if err != nil {
		return true, err
	}
	if version != c.local.version {
		return true, lunavault.ErrConflict
	}
	p := c.remote.Path
	if p == "" {
		p = c.local.path
	}
	if err := r.Remote.Upload(ctx, p, data, c.remote.Rev); err != nil {
		return false, err
	}
	r.state.Files[c.key] = c.local.hash
	r.result.Uploaded++
	return false, nil
}

func (r *run) problem(p string, err error) {
	r.result.Problems = append(r.result.Problems, Problem{p, err.Error()})
}
