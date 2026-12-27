//go:build !js

package desktop

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// ServiceStartup 由 Wails 在啟動時呼叫。
func (s *Service) ServiceStartup(context.Context, application.ServiceOptions) error {
	s.start()
	return nil
}
