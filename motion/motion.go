// Package motion 讀取以 JSON 保存的講解動畫。
// 只處理檔案與結構，不負責繪圖，也不依賴 Vault 的其他內容。
package motion

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// SchemaVersion 是目前支援的格式版本。
const SchemaVersion = 1

const kind = "motion"

var (
	// ErrNotFound 表示沒有這個動畫。
	ErrNotFound = errors.New("找不到動畫")
	// ErrDuplicateID 表示同一 ID 有多個檔案。
	ErrDuplicateID = errors.New("動畫的 ID 重複")
	// ErrInvalid 表示內容不符合格式。
	ErrInvalid = errors.New("動畫格式錯誤")
	// ErrNewer 表示格式版本較新。
	ErrNewer = errors.New("動畫格式較新")

	errOther = errors.New("不是動畫") // 其他用途的 JSON，直接略過
)

// Motion 是通過檢查的動畫。
type Motion struct {
	ID    string
	Title string
	JSON  []byte // 原始內容，交給畫面繪製
}

// document 只列出需要檢查的欄位，元件各自的設定由繪圖端處理。
type document struct {
	Schema   int                        `json:"schema"`
	Kind     string                     `json:"kind"`
	ID       string                     `json:"id"`
	Title    string                     `json:"title"`
	Seconds  float64                    `json:"seconds"`
	Height   *float64                   `json:"height"`
	Param    string                     `json:"param"`
	Variants map[string]json.RawMessage `json:"variants"`
	Captions []struct {
		At   *float64 `json:"at"`
		Text *string  `json:"text"`
	} `json:"captions"`
	Layers []struct {
		Type string    `json:"type"`
		X    *float64  `json:"x"`
		Y    *float64  `json:"y"`
		Time []float64 `json:"time"`
	} `json:"layers"`
}

// Parse 解析並檢查動畫。
func Parse(data []byte) (*Motion, error) {
	var head struct {
		Schema int    `json:"schema"`
		Kind   string `json:"kind"`
	}
	if !json.Valid(data) {
		return nil, fmt.Errorf("%w：不是正確的 JSON", ErrInvalid)
	}
	if json.Unmarshal(data, &head) != nil || head.Kind != kind {
		return nil, errOther
	}
	if head.Schema > SchemaVersion { // 較新的格式可能有不同結構，不再往下檢查
		return nil, fmt.Errorf("%w：版本 %d", ErrNewer, head.Schema)
	}
	var d document
	if err := json.Unmarshal(data, &d); err != nil {
		var wrong *json.UnmarshalTypeError
		if errors.As(err, &wrong) {
			return nil, fmt.Errorf("%w：%s 的型別錯誤", ErrInvalid, wrong.Field)
		}
		return nil, fmt.Errorf("%w：%v", ErrInvalid, err)
	}
	if problem := d.check(); problem != "" {
		return nil, fmt.Errorf("%w：%s", ErrInvalid, problem)
	}
	return &Motion{ID: d.ID, Title: d.Title, JSON: data}, nil
}

func (d *document) check() string {
	switch {
	case strings.TrimSpace(d.ID) == "":
		return "缺少 id"
	case d.Seconds <= 0:
		return "seconds 應為正數"
	case d.Height != nil && (*d.Height < 40 || *d.Height > 280):
		return "height 應為 40 到 280"
	case d.Param != "" && len(d.Variants) == 0:
		return "有 param 時需要 variants"
	case d.Captions == nil:
		return "缺少 captions"
	case d.Layers == nil:
		return "缺少 layers"
	}
	for i, c := range d.Captions {
		if c.At == nil || c.Text == nil {
			return fmt.Sprintf("第 %d 則說明缺少 at 或 text", i+1)
		}
	}
	for i, l := range d.Layers {
		switch {
		case l.Type == "":
			return fmt.Sprintf("第 %d 個元件缺少 type", i+1)
		case l.X == nil || l.Y == nil:
			return fmt.Sprintf("第 %d 個元件缺少座標", i+1)
		case l.Time != nil && (len(l.Time) != 2 || l.Time[0] >= l.Time[1]):
			return fmt.Sprintf("第 %d 個元件的 time 應為 [開始, 結束]", i+1)
		}
	}
	return ""
}
