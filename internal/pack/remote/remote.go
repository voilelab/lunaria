// Package remote 從網址下載內容包。
package remote

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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

// Client 下載內容包。
type Client struct {
	http           *http.Client
	apiURL, rawURL string
}

// New 建立 Client。
func New(c *http.Client) *Client {
	return &Client{c, "https://api.github.com", "https://raw.githubusercontent.com"}
}

// Pack 是網址目前提供的版本。
type Pack struct {
	Stamp string // 內容變動時會改變
	zip   func(context.Context) ([]byte, error)
	data  []byte // 查詢版本時已經下載的 zip，用過就放掉
}

// Release 放掉已經下載的內容，之後 Read 會重新下載。
func (p *Pack) Release() { p.data = nil }

// Read 下載並檢查內容。
func (p *Pack) Read(ctx context.Context) (*pack.Source, error) {
	data := p.data
	p.Release()
	if data == nil {
		var err error
		if data, err = p.zip(ctx); err != nil {
			return nil, err
		}
	}
	s, err := pack.ReadZip(data)
	if err != nil {
		return nil, err
	}
	s.Stamp = p.Stamp
	return s, nil
}

// Normalize 檢查並整理使用者輸入的網址。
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
	return u.String(), nil
}

// Open 查詢網址目前的版本。GitHub repo 只查 commit，其他網址要下載整個 zip。
func (c *Client) Open(ctx context.Context, address string) (*Pack, error) {
	address, err := Normalize(address)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	if r, file := parseGitHub(u); r != nil {
		if file == "" {
			return c.openRepo(ctx, r)
		}
		address = c.rawFile(r, r.ref, file)
	}
	download := func(ctx context.Context) ([]byte, error) { return c.get(ctx, address, "", pack.MaxArchive) }
	data, err := download(ctx)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	return &Pack{hex.EncodeToString(sum[:]), download, data}, nil
}

// statusError 是伺服器拒絕的回應。
type statusError struct {
	host string
	code int
}

func (e *statusError) Error() string {
	if e.code == http.StatusNotFound {
		return e.host + " 找不到這個網址"
	}
	return fmt.Sprintf("%s 拒絕了請求（%d）", e.host, e.code)
}

// get 下載一個網址，遇到暫時性的錯誤時重試。
func (c *Client) get(ctx context.Context, address, accept string, limit int64) ([]byte, error) {
	for i := 0; ; i++ {
		data, canRetry, err := c.once(ctx, address, accept, limit)
		if err == nil || !canRetry || i+1 == attempts {
			return data, err
		}
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(retryDelay << i):
		}
	}
}

func (c *Client) once(ctx context.Context, address, accept string, limit int64) (data []byte, canRetry bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, false, err
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	res, err := c.http.Do(req)
	if err != nil { // 瀏覽器不說明原因，被 CORS 或 CSP 擋下時也一樣
		return nil, true, fmt.Errorf("無法從 %s 下載。請檢查網路；若網站不開放讀取，可以先下載 zip 再上傳", req.URL.Host)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, res.StatusCode >= 500, &statusError{req.URL.Host, res.StatusCode}
	}
	data, err = io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, true, fmt.Errorf("與 %s 的連線中斷", req.URL.Host)
	}
	if int64(len(data)) > limit {
		return nil, false, fmt.Errorf("檔案超過 %d MB", limit>>20)
	}
	return data, false, nil
}
