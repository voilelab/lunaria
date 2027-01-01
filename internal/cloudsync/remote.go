// Package cloudsync 讓 Vault 與雲端資料夾雙向同步，不綁定特定的雲端服務。
package cloudsync

import (
	"context"
	"errors"
)

var (
	// ErrChanged 表示雲端檔案已不是指定的版本，或新檔的位置已被占用。
	ErrChanged = errors.New("雲端檔案已變動")
	// ErrRejected 表示雲端不接受這個檔案，例如檔名不合規定。不影響其他檔案。
	ErrRejected = errors.New("雲端不接受這個檔案")
	// ErrUnauthorized 表示授權已過期或被撤銷，需要重新連線。
	ErrUnauthorized = errors.New("雲端授權已失效，請重新連線")
)

// File 是雲端上的一個檔案。
type File struct {
	Path string // 以斜線分隔的相對路徑
	Rev  string // 雲端的版本，寫入時用來核對
	Hash string // 內容雜湊，算法與 Remote.Hash 相同
}

// Remote 是雲端上的同步資料夾。ErrChanged、ErrRejected 以外的錯誤會中止同步。
type Remote interface {
	// Account 是帳號的識別碼。
	Account() string
	// Hash 以雲端的算法計算內容雜湊，不可為空字串。
	Hash(data []byte) string
	// List 列出全部檔案，無法列完時必須回傳錯誤。
	List(ctx context.Context) ([]File, error)
	Download(ctx context.Context, f File) ([]byte, error)
	// Upload 寫入檔案。rev 為空時只能新增，否則只取代該版本，不符時回傳 ErrChanged。
	Upload(ctx context.Context, path string, data []byte, rev string) error
	// Delete 刪除指定版本的檔案，不符時回傳 ErrChanged。
	Delete(ctx context.Context, f File) error
}
