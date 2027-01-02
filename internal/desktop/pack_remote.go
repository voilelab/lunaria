package desktop

import (
	"context"
	"time"

	"github.com/voilelab/lunaria/internal/pack"
	"github.com/voilelab/lunaria/internal/pack/remote"
	"github.com/voilelab/lunaria/lunavault"
)

const (
	fetchTimeout  = 10 * time.Minute
	checkInterval = time.Hour // 背景檢查網址的間隔，手動檢查不受限
)

// remoteCheck 是上次在背景檢查某個網址的結果。
type remoteCheck struct {
	at  time.Time
	src *pack.Source // 有更新時才保留
}

// fetch 下載並讀取網址目前的內容。
func (s *Service) fetch(address string) (*pack.Source, error) {
	ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
	defer cancel()
	return remote.Fetch(ctx, s.http, address)
}

// hasRemoteUpdate 在背景檢查網址。下載失敗視為沒有更新，間隔過後再試。
func (s *Service) hasRemoteUpdate(v *lunavault.Vault, id, address string) bool {
	s.remoteMu.Lock()
	defer s.remoteMu.Unlock()
	c, ok := s.checks[address]
	if !ok || time.Since(c.at) > checkInterval {
		c = remoteCheck{at: time.Now()}
		c.src, _ = s.fetch(address)
	}
	if !hasUpdate(v, id, c.src) {
		c.src = nil // 不占著記憶體
	}
	if s.checks == nil {
		s.checks = map[string]remoteCheck{}
	}
	s.checks[address] = c
	return c.src != nil
}

// hasUpdate 判斷來源是否有可以套用的更新。
func hasUpdate(v *lunavault.Vault, id string, src *pack.Source) bool {
	if src == nil || src.ID != id || len(src.Problems) > 0 {
		return false
	}
	ok, _ := pack.HasUpdate(v, src)
	return ok
}
