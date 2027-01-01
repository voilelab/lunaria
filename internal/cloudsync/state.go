package cloudsync

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"time"

	"github.com/voilelab/lunaria/util/safefs"
)

const stateFile = "sync.json"

// State 是這台裝置上次同步的結果，不能放進會同步的 Vault。
type State struct {
	Account string `json:"account"`
	Vault   string `json:"vault"`
	// SyncedAt 是上次完整跑完的時間。
	SyncedAt time.Time `json:"synced_at"`
	// Files 是上次同步時各檔案的內容雜湊，以 key 為鍵。
	Files map[string]string `json:"files"`
}

// LoadState 讀取同步紀錄。沒有或已損壞時回傳空的紀錄，下次同步會當成新裝置。
func LoadState(dir string) (*State, error) {
	empty := &State{}
	d, err := safefs.Open(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return empty, nil
	}
	if err != nil {
		return nil, err
	}
	defer d.Close()
	data, _, err := d.Read(stateFile)
	if errors.Is(err, fs.ErrNotExist) {
		return empty, nil
	}
	if err != nil {
		return nil, err
	}
	s := &State{}
	if json.Unmarshal(data, s) != nil {
		return empty, nil
	}
	return s, nil
}

// Save 寫入同步紀錄。
func (s *State) Save(dir string) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	d, err := safefs.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	_, version, err := d.Read(stateFile)
	if errors.Is(err, fs.ErrNotExist) {
		_, err = d.Create(stateFile, data)
		return err
	}
	if err != nil {
		return err
	}
	_, err = d.Replace(stateFile, data, version)
	return err
}
