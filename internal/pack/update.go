package pack

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"

	"github.com/voilelab/lunaria/lunavault"
)

// digest 是來源所有物件的摘要，用來判斷來源是否變動。
func (s *Source) digest() string {
	h := sha256.New()
	for _, i := range s.Items() {
		fmt.Fprintf(h, "%q %q %q\n", i.Kind, i.ID, i.Version)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// HasUpdate 判斷是否該提示更新。已套用、略過或停止追蹤的不提示。
func HasUpdate(v *lunavault.Vault, s *Source) (bool, error) {
	in, err := load(v, s.ID)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if in.IsPaused || in.Handled == s.digest() { // 不必比對整個 Vault
		return false, nil
	}
	p, err := NewPlan(v, s)
	if err != nil {
		return false, err
	}
	return p.HasChanges, nil
}

// IsHandled 判斷網址來源的這個版本是否已處理過，或不需要檢查。
func (in *Installed) IsHandled(stamp string) bool { return in.IsPaused || in.Stamp == stamp }

// Dismiss 略過這一版，來源再有變動時才提示。
func (p *Plan) Dismiss(v *lunavault.Vault) error {
	in, err := load(v, p.Pack.ID)
	if err != nil {
		return err
	}
	in.Handled, in.Stamp = p.digest, p.stamp
	return in.save(v)
}

// SetPaused 停止或重新追蹤一個內容包，不動任何筆記。
func SetPaused(v *lunavault.Vault, id string, isPaused bool) error {
	if !validID.MatchString(id) {
		return errors.New("內容包的 ID 不正確")
	}
	in, err := load(v, id)
	if err != nil {
		return err
	}
	in.IsPaused = isPaused
	return in.save(v)
}
