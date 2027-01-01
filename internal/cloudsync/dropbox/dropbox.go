// Package dropbox 以 Dropbox 的 App folder 作為同步資料夾。
package dropbox

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/voilelab/lunaria/internal/cloudsync"
)

const (
	blockSize = 4 << 20
	maxUpload = 150 << 20 // 單次上傳的上限
)

// Client 存取一個帳號的 App folder。
type Client struct {
	account, token      string
	apiURL, contentURL  string
	maxWait, firstRetry time.Duration
}

var _ cloudsync.Remote = (*Client)(nil)

// New 以短效 token 建立連線，account 是換取 token 時得到的 account_id。
func New(account, token string) *Client {
	return &Client{
		account: account, token: token,
		apiURL: "https://api.dropboxapi.com/2", contentURL: "https://content.dropboxapi.com/2",
		maxWait: maxWait, firstRetry: firstRetry,
	}
}

func (c *Client) Account() string { return "dropbox:" + c.account }

// Hash 計算 Dropbox 的 content_hash：各 4 MB 區塊的 SHA-256 串接後再算一次。
func (c *Client) Hash(data []byte) string {
	all := sha256.New()
	for len(data) > 0 {
		n := min(blockSize, len(data))
		sum := sha256.Sum256(data[:n])
		all.Write(sum[:])
		data = data[n:]
	}
	return hex.EncodeToString(all.Sum(nil))
}

type entry struct {
	Tag       string `json:".tag"`
	Name      string `json:"name"`
	PathLower string `json:"path_lower"`
	Rev       string `json:"rev"`
	Hash      string `json:"content_hash"`
}

func (c *Client) List(ctx context.Context) ([]cloudsync.File, error) {
	var entries []entry
	endpoint, arg := "/files/list_folder", map[string]any{
		"path": "", "recursive": true, "limit": 2000, "include_non_downloadable_files": false,
	}
	for {
		data, err := c.call(ctx, endpoint, arg)
		if err != nil {
			return nil, fmt.Errorf("無法列出雲端檔案：%w", err)
		}
		var page struct {
			Entries []entry `json:"entries"`
			Cursor  string  `json:"cursor"`
			HasMore bool    `json:"has_more"`
		}
		if err := json.Unmarshal(data, &page); err != nil {
			return nil, fmt.Errorf("無法列出雲端檔案：%w", err)
		}
		entries = append(entries, page.Entries...)
		if !page.HasMore {
			return files(entries), nil
		}
		endpoint, arg = "/files/list_folder/continue", map[string]any{"cursor": page.Cursor}
	}
}

// files 只留下檔案。path_display 只保證最後一段的大小寫，所以逐層以各資料夾的名稱組成路徑。
func files(entries []entry) []cloudsync.File {
	names := map[string]string{}
	for _, e := range entries {
		names[e.PathLower] = e.Name
	}
	var out []cloudsync.File
	for _, e := range entries {
		if e.Tag != "file" {
			continue
		}
		parts := strings.Split(strings.TrimPrefix(e.PathLower, "/"), "/")
		at := ""
		for i, part := range parts {
			at += "/" + part
			if name, ok := names[at]; ok {
				parts[i] = name
			}
		}
		out = append(out, cloudsync.File{Path: strings.Join(parts, "/"), Rev: e.Rev, Hash: e.Hash})
	}
	return out
}

func (c *Client) Download(ctx context.Context, f cloudsync.File) ([]byte, error) {
	return c.transfer(ctx, "/files/download", map[string]any{"path": "/" + f.Path}, nil)
}

func (c *Client) Upload(ctx context.Context, path string, data []byte, rev string) error {
	if len(data) > maxUpload {
		return fmt.Errorf("%w：超過 150 MB", cloudsync.ErrRejected)
	}
	mode := map[string]any{".tag": "add"}
	if rev != "" {
		mode = map[string]any{".tag": "update", "update": rev}
	}
	if data == nil {
		data = []byte{}
	}
	_, err := c.transfer(ctx, "/files/upload", map[string]any{
		"path": "/" + path, "mode": mode, "autorename": false, "mute": true, "content_hash": c.Hash(data),
	}, data)
	return err
}

func (c *Client) Delete(ctx context.Context, f cloudsync.File) error {
	_, err := c.call(ctx, "/files/delete_v2", map[string]any{"path": "/" + f.Path, "parent_rev": f.Rev})
	return err
}
