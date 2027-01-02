package desktop

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"

	"github.com/voilelab/lunaria/util/safefs"
)

const configFile = "config.json"

// config 只存這台電腦的狀態，不屬於 Vault。
type config struct {
	LastVault string `json:"last_vault"`
	LastDeck  string `json:"last_deck,omitempty"` // 未綁定牌組的儀式預選用
	// PackSources 是各內容包的來源資料夾或網址。
	PackSources map[string]string `json:"pack_sources,omitempty"`
}

func loadConfig(dir string) (config, error) {
	d, err := safefs.Open(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return config{}, nil
	}
	if err != nil {
		return config{}, err
	}
	defer d.Close()
	data, _, err := d.Read(configFile)
	if errors.Is(err, fs.ErrNotExist) {
		return config{}, nil
	}
	if err != nil {
		return config{}, err
	}
	var c config
	if json.Unmarshal(data, &c) != nil { // 損壞時重新開始，不影響 Vault
		return config{}, nil
	}
	return c, nil
}

func (c config) save(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	d, err := safefs.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	_, version, err := d.Read(configFile)
	if errors.Is(err, fs.ErrNotExist) {
		_, err = d.Create(configFile, data)
		return err
	}
	if err != nil {
		return err
	}
	_, err = d.Replace(configFile, data, version)
	return err
}
