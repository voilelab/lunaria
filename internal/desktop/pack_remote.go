package desktop

import (
	"context"
	"time"

	"github.com/voilelab/lunaria/internal/pack"
	"github.com/voilelab/lunaria/internal/pack/remote"
)

const (
	fetchTimeout  = 10 * time.Minute
	checkInterval = time.Hour // 背景檢查網址的間隔，手動檢查不受限
)

// remoteCheck 是上次在背景檢查某個網址的結果。
type remoteCheck struct {
	at  time.Time
	now *remote.Pack // 檢查失敗時為 nil
	src *pack.Source // 有新版本時才下載
}

// fetch 下載並讀取網址目前的內容。
func (s *Service) fetch(address string) (*pack.Source, error) {
	ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
	defer cancel()
	p, err := s.remote.Open(ctx, address)
	if err != nil {
		return nil, err
	}
	return p.Read(ctx)
}

// fetchNew 在背景檢查網址，沒有新版本時回傳 nil。
func (s *Service) fetchNew(in *pack.Installed, address string) (*pack.Source, error) {
	s.remoteMu.Lock()
	defer s.remoteMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
	defer cancel()
	c, ok := s.checks[address]
	if !ok || time.Since(c.at) > checkInterval {
		c = remoteCheck{at: time.Now()}
		var err error
		c.now, err = s.remote.Open(ctx, address)
		s.keepCheck(address, c) // 失敗也記下，避免一直重試
		if err != nil {
			return nil, err
		}
	}
	if c.now == nil {
		return nil, nil
	}
	if in.IsHandled(c.now.Stamp) {
		c.now.Release()
		if c.src != nil { // 不再需要
			c.src = nil
			s.keepCheck(address, c)
		}
		return nil, nil
	}
	if c.src == nil {
		var err error
		if c.src, err = c.now.Read(ctx); err != nil {
			s.keepCheck(address, remoteCheck{at: c.at})
			return nil, err
		}
		s.keepCheck(address, c)
	}
	return c.src, nil
}

func (s *Service) keepCheck(address string, c remoteCheck) {
	if s.checks == nil {
		s.checks = map[string]remoteCheck{}
	}
	s.checks[address] = c
}
