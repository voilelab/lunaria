package remote

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"

	"github.com/voilelab/lunaria/internal/pack"
	"github.com/voilelab/lunaria/lunavault"
)

const (
	maxTree   = 32 << 20
	maxFiles  = 10000
	downloads = 8 // 同時下載的檔案數
)

// repo 是 GitHub repo 的某個版本與資料夾。
type repo struct{ owner, name, ref, dir string }

// parseGitHub 解讀 GitHub 的網址，file 是 repo 裡的單一檔案。不是 repo 時回傳 nil。
// 無法分辨含斜線的分支與資料夾，一律當成資料夾。
func parseGitHub(u *url.URL) (r *repo, file string) {
	if h := strings.ToLower(u.Host); h != "github.com" && h != "www.github.com" {
		return nil, ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 {
		return nil, ""
	}
	r = &repo{owner: parts[0], name: strings.TrimSuffix(parts[1], ".git"), ref: "HEAD"}
	rest := parts[2:]
	switch {
	case len(rest) == 0:
		return r, ""
	case len(rest) >= 2 && rest[0] == "tree":
		r.ref, r.dir = rest[1], path.Join(rest[2:]...)
		return r, ""
	case len(rest) >= 3 && (rest[0] == "blob" || rest[0] == "raw"):
		r.ref = rest[1]
		return r, path.Join(rest[2:]...)
	case len(rest) >= 2 && rest[0] == "archive": // 「Download ZIP」的網址，瀏覽器不能直接讀
		ref := strings.Join(rest[1:], "/")
		for _, prefix := range []string{"refs/heads/", "refs/tags/"} {
			ref = strings.TrimPrefix(ref, prefix)
		}
		if name, ok := strings.CutSuffix(ref, ".zip"); ok {
			r.ref = name
			return r, ""
		}
	}
	return nil, ""
}

func escape(p string) string {
	parts := strings.Split(p, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

func (c *Client) rawFile(r *repo, ref, file string) string {
	return c.rawURL + "/" + escape(path.Join(r.owner, r.name, ref, file))
}

// api 查詢 repo，並把錯誤換成看得懂的說明。
func (c *Client) api(ctx context.Context, r *repo, p, accept string) ([]byte, error) {
	data, err := c.get(ctx, c.apiURL+"/repos/"+escape(r.owner+"/"+r.name)+p, accept, maxTree)
	var status *statusError
	if errors.As(err, &status) {
		switch status.code {
		case http.StatusNotFound, http.StatusUnprocessableEntity:
			return nil, errors.New("找不到這個 GitHub repo 或分支。私人的 repo 請先下載 zip 再上傳")
		case http.StatusForbidden, http.StatusTooManyRequests:
			return nil, errors.New("GitHub 暫時不讓這個網路查詢，請一小時後再試，或先下載 zip 再上傳")
		}
	}
	return data, err
}

func (c *Client) openRepo(ctx context.Context, r *repo) (*Pack, error) {
	data, err := c.api(ctx, r, "/commits/"+escape(r.ref), "application/vnd.github.sha")
	if err != nil {
		return nil, err
	}
	commit := strings.TrimSpace(string(data))
	return &Pack{Stamp: path.Join(commit, r.dir), zip: func(ctx context.Context) ([]byte, error) { return c.archive(ctx, r, commit) }}, nil
}

// archive 下載內容包需要的檔案並包成 zip。GitHub 的 zip 不開放瀏覽器讀取，所以逐檔下載。
func (c *Client) archive(ctx context.Context, r *repo, commit string) ([]byte, error) {
	data, err := c.api(ctx, r, "/git/trees/"+url.PathEscape(commit)+"?recursive=1", "")
	if err != nil {
		return nil, err
	}
	var tree struct {
		Tree []struct {
			Path, Mode, Type string
			Size             int64
		}
		Truncated bool
	}
	if err := json.Unmarshal(data, &tree); err != nil {
		return nil, fmt.Errorf("無法解讀 GitHub 的回應：%w", err)
	}
	if tree.Truncated {
		return nil, errors.New("這個 repo 的檔案太多，請改為下載 zip 再上傳")
	}
	sizes := map[string]int64{}
	var notes []string
	for _, f := range tree.Tree {
		name := f.Path
		if r.dir != "" {
			var ok bool
			if name, ok = strings.CutPrefix(name, r.dir+"/"); !ok {
				continue
			}
		}
		if f.Type != "blob" || f.Mode == "120000" || strings.HasPrefix(name, ".") || strings.Contains(name, "/.") {
			continue
		}
		sizes[name] = f.Size
		if path.Base(name) == pack.ManifestFile || strings.EqualFold(path.Ext(name), ".md") {
			notes = append(notes, name)
		}
	}

	var out bytes.Buffer
	w := zip.NewWriter(&out)
	var total int64
	var images []string
	seen := map[string]bool{}
	add := func(names []string) error {
		for _, name := range names {
			total += sizes[name]
		}
		if len(names) > maxFiles || total > pack.MaxArchive {
			return errors.New("內容包的檔案太多")
		}
		return c.each(ctx, names, func(name string) string { return c.rawFile(r, commit, path.Join(r.dir, name)) }, func(name string, data []byte) error {
			if !lunavault.IsImage(name) {
				for _, image := range lunavault.Images(name, data) {
					if _, ok := sizes[image]; ok && lunavault.IsImage(image) && !seen[image] {
						seen[image] = true
						images = append(images, image)
					}
				}
			}
			f, err := w.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
			if err == nil {
				_, err = f.Write(data)
			}
			return err
		})
	}
	if err := add(notes); err != nil {
		return nil, err
	}
	if err := add(images); err != nil { // 只下載筆記引用的
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// each 同時下載多個檔案，每次只呼叫一個 use。有任何失敗就全部停止。
func (c *Client) each(ctx context.Context, names []string, address func(string) string, use func(string, []byte) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	queue := make(chan string)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range min(downloads, len(names)) {
		wg.Go(func() {
			for name := range queue {
				data, err := c.get(ctx, address(name), "", pack.MaxArchive)
				if err == nil {
					mu.Lock()
					err = use(name, data)
					mu.Unlock()
				}
				if err != nil {
					cancel(fmt.Errorf("%s：%w", name, err))
				}
			}
		})
	}
	for _, name := range names {
		if ctx.Err() != nil {
			break
		}
		queue <- name
	}
	close(queue)
	wg.Wait()
	return cmp.Or(context.Cause(ctx), ctx.Err())
}
