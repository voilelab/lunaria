// Package remote 從網址下載內容包的壓縮檔。
package remote

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/voilelab/lunaria/internal/pack"
)

const (
	attempts   = 3
	retryDelay = 500 * time.Millisecond // 之後每次加倍
)

// Normalize 檢查並整理使用者輸入的網址。GitHub 的檔案頁面會換成檔案本身的網址。
func Normalize(text string) (string, error) {
	text = strings.TrimSpace(text)
	if !strings.Contains(text, "://") {
		text = "https://" + text
	}
	u, err := url.Parse(text)
	switch {
	case err != nil || u.Host == "":
		return "", errors.New("網址不正確")
	case u.Scheme != "https":
		return "", errors.New("網址要以 https:// 開頭")
	case u.User != nil:
		return "", errors.New("網址不能含有帳號密碼")
	}
	u.Fragment = ""
	if h := strings.ToLower(u.Host); h != "github.com" && h != "www.github.com" {
		return u.String(), nil
	}
	parts := strings.Split(strings.Trim(u.EscapedPath(), "/"), "/")
	switch {
	case len(parts) <= 2 || parts[2] == "tree":
		return "", errors.New("這是 GitHub 的 repo 頁面，請改貼 zip 或 tar.gz 檔的網址")
	case len(parts) >= 5 && (parts[2] == "blob" || parts[2] == "raw"):
		return "https://raw.githubusercontent.com/" + strings.Join(append(parts[:2:2], parts[3:]...), "/"), nil
	}
	return u.String(), nil
}

// Fetch 下載並檢查壓縮檔裡的內容包。
func Fetch(ctx context.Context, c *http.Client, address string) (*pack.Source, error) {
	for i := 0; ; i++ {
		data, canRetry, err := get(ctx, c, address)
		if err == nil {
			return pack.ReadArchive(data)
		}
		if !canRetry || i+1 == attempts {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(retryDelay << i):
		}
	}
}

func get(ctx context.Context, c *http.Client, address string) (data []byte, canRetry bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, false, err
	}
	host := req.URL.Host
	res, err := c.Do(req)
	if err != nil { // 瀏覽器不說明原因，被 CORS 或 CSP 擋下時也一樣
		return nil, true, fmt.Errorf("無法從 %s 下載。請檢查網路；若網站不開放讀取，可以先下載再上傳", host)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return nil, false, fmt.Errorf("%s 找不到這個檔案", host)
	case res.StatusCode != http.StatusOK:
		return nil, res.StatusCode >= 500, fmt.Errorf("%s 拒絕了請求（%d）", host, res.StatusCode)
	}
	data, err = io.ReadAll(io.LimitReader(res.Body, pack.MaxArchive+1)) // 太大時由 ReadArchive 回報
	if err != nil {
		return nil, true, fmt.Errorf("與 %s 的連線中斷", host)
	}
	return data, false, nil
}
