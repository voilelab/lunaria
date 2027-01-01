package dropbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/voilelab/lunaria/internal/cloudsync"
)

const (
	attempts   = 5
	firstRetry = time.Second     // 之後每次加倍
	maxWait    = 2 * time.Minute // 要求等更久時直接中止
)

// call 呼叫以 JSON 傳遞參數的端點。
func (c *Client) call(ctx context.Context, endpoint string, arg any) ([]byte, error) {
	body, err := json.Marshal(arg)
	if err != nil {
		return nil, err
	}
	return c.send(ctx, c.apiURL+endpoint, http.Header{"Content-Type": {"application/json"}}, body)
}

// transfer 呼叫傳輸檔案內容的端點，參數放在標頭。content 為 nil 表示下載。
func (c *Client) transfer(ctx context.Context, endpoint string, arg any, content []byte) ([]byte, error) {
	data, err := json.Marshal(arg)
	if err != nil {
		return nil, err
	}
	h := http.Header{"Dropbox-Api-Arg": {ascii(data)}}
	if content != nil {
		h.Set("Content-Type", "application/octet-stream")
	}
	return c.send(ctx, c.contentURL+endpoint, h, content)
}

// ascii 跳脫 JSON 中的非 ASCII 字元與 DEL，才能放進標頭。
func ascii(data []byte) string {
	var b strings.Builder
	for _, r := range string(data) {
		if r < 0x7f {
			b.WriteRune(r)
			continue
		}
		for _, u := range utf16.AppendRune(nil, r) {
			fmt.Fprintf(&b, `\u%04x`, u)
		}
	}
	return b.String()
}

// send 送出請求，遇到暫時性的錯誤時等待後重試。
func (c *Client) send(ctx context.Context, url string, h http.Header, body []byte) ([]byte, error) {
	h.Set("Authorization", "Bearer "+c.token)
	backoff := c.firstRetry
	for i := 1; ; i++ {
		data, wait, err := c.once(ctx, url, h, body)
		if err == nil || wait < 0 || i == attempts || ctx.Err() != nil {
			return data, err
		}
		if wait > c.maxWait {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(max(wait, backoff)):
		}
		backoff *= 2
	}
}

// once 送出一次。失敗時 wait 是重試前至少要等的時間，負值表示不該重試。
func (c *Client) once(ctx context.Context, url string, h http.Header, body []byte) (data []byte, wait time.Duration, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, -1, err
	}
	req.Header = h.Clone()
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("無法連線到 Dropbox：%w", err)
	}
	defer res.Body.Close()
	data, err = io.ReadAll(res.Body)
	if err != nil {
		return nil, 0, fmt.Errorf("與 Dropbox 的連線中斷：%w", err)
	}
	if res.StatusCode == http.StatusOK {
		return data, 0, nil
	}
	wait, err = failure(res, data)
	return nil, wait, err
}

// failure 解讀失敗的回應。
func failure(res *http.Response, data []byte) (wait time.Duration, err error) {
	var body struct {
		Summary string `json:"error_summary"`
		Error   struct {
			RetryAfter int `json:"retry_after"`
		} `json:"error"`
	}
	_ = json.Unmarshal(data, &body) // 也可能是純文字
	has := func(s string) bool { return strings.Contains(body.Summary, s) }
	switch code := res.StatusCode; {
	case code == http.StatusUnauthorized && has("missing_scope"):
		return -1, errors.New("Dropbox App 沒有需要的檔案權限")
	case code == http.StatusUnauthorized:
		return -1, cloudsync.ErrUnauthorized
	case code == http.StatusTooManyRequests, has("too_many_write_operations"):
		// 瀏覽器可能讀不到標頭，改用內容裡的秒數
		seconds, err := strconv.Atoi(res.Header.Get("Retry-After"))
		if err != nil {
			seconds = body.Error.RetryAfter
		}
		return time.Duration(seconds) * time.Second, errors.New("Dropbox 目前太忙，請稍後再試")
	case code >= 500 && code != http.StatusInsufficientStorage:
		return 0, fmt.Errorf("Dropbox 暫時無法使用（%d）", code)
	case code != http.StatusConflict:
		return -1, fmt.Errorf("Dropbox 拒絕了請求（%d）：%s", code, bytes.TrimSpace(data[:min(len(data), 200)]))
	case has("/insufficient_space"):
		return -1, errors.New("Dropbox 的空間不足")
	case has("/conflict/folder"), has("/conflict/file_ancestor"):
		return -1, fmt.Errorf("%w：同名的資料夾或檔案占用了位置", cloudsync.ErrRejected)
	case has("/conflict"), has("/not_found"):
		return -1, cloudsync.ErrChanged
	case has("/malformed_path"), has("/disallowed_name"):
		return -1, fmt.Errorf("%w：檔名不合 Dropbox 的規定", cloudsync.ErrRejected)
	case has("/restricted_content"):
		return -1, fmt.Errorf("%w：內容受到限制", cloudsync.ErrRejected)
	}
	return -1, fmt.Errorf("Dropbox 回報錯誤：%s", body.Summary)
}
