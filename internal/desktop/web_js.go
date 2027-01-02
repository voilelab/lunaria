package desktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"reflect"
	"syscall/js"
)

// RunWeb 在瀏覽器中提供 API，檔案系統由 frontend/src/web 模擬。不會返回。
func RunWeb() {
	s := New(Options{
		ConfigDir:   "/config",
		PickFolder:  func(string, string, bool) (string, error) { return "/", nil }, // 初始 Vault 存在瀏覽器裡
		PickImages:  pickImages,
		PickArchive: pickArchive,
	})
	s.start()
	if st := s.State(); !st.IsOpen && st.Error == "" { // 第一次開啟
		if _, err := s.CreateVault(); err != nil {
			s.lastError = err.Error()
		}
	}
	s.opts.PickFolder = pickFolder
	methods := bind(s)
	host := js.Global().Get("lunaria")
	// call(id, 參數 JSON, resolve, reject)
	host.Set("call", js.FuncOf(func(_ js.Value, args []js.Value) any {
		id, input, resolve, reject := uint32(args[0].Int()), args[1].String(), args[2], args[3]
		go func() { // 檔案操作會等待 JS，不能占用事件迴圈
			out, err := invoke(methods[id], input)
			if err != nil {
				reject.Invoke(err.Error())
				return
			}
			resolve.Invoke(out)
		}()
		return nil
	}))
	// packImage(路徑, done) 取得內容包預覽中的圖片，沒有時為 null
	host.Set("packImage", js.FuncOf(func(_ js.Value, args []js.Value) any {
		name, done := args[0].String(), args[1]
		go func() {
			s.mu.RLock()
			p := s.pending
			s.mu.RUnlock()
			if p != nil && p.plan != nil {
				if data, ok := p.plan.Image(name); ok {
					out := js.Global().Get("Uint8Array").New(len(data))
					js.CopyBytesToJS(out, data)
					done.Invoke(out)
					return
				}
			}
			done.Invoke(nil)
		}()
		return nil
	}))
	host.Call("ready")
	select {}
}

// bind 以 Wails 產生 bindings 時的編號對應方法。
func bind(s *Service) map[uint32]reflect.Value {
	v := reflect.ValueOf(s)
	t := v.Type()
	methods := map[uint32]reflect.Value{}
	for i := range t.NumMethod() {
		h := fnv.New32a()
		fmt.Fprintf(h, "%s.%s.%s", t.Elem().PkgPath(), t.Elem().Name(), t.Method(i).Name)
		methods[h.Sum32()] = v.Method(i)
	}
	return methods
}

// invoke 呼叫方法並把結果轉成 JSON。
func invoke(m reflect.Value, input string) (out string, err error) {
	defer func() {
		if e := recover(); e != nil {
			err = fmt.Errorf("內部錯誤：%v", e)
		}
	}()
	if !m.IsValid() {
		return "", errors.New("未知的方法")
	}
	var raw []json.RawMessage
	if err := json.Unmarshal([]byte(input), &raw); err != nil {
		return "", err
	}
	if len(raw) != m.Type().NumIn() {
		return "", errors.New("參數數量不符")
	}
	args := make([]reflect.Value, len(raw))
	for i, r := range raw {
		p := reflect.New(m.Type().In(i))
		if err := json.Unmarshal(r, p.Interface()); err != nil {
			return "", err
		}
		args[i] = p.Elem()
	}
	var value any
	for _, r := range m.Call(args) {
		if r.Type() != reflect.TypeFor[error]() {
			value = r.Interface()
		} else if !r.IsNil() {
			return "", r.Interface().(error)
		}
	}
	data, err := json.Marshal(value)
	return string(data), err
}

// pickFolder 由瀏覽器選資料夾並取得授權，回傳掛載後的路徑。
func pickFolder(_, _ string, isWritable bool) (string, error) {
	type result struct{ path, message string }
	c := make(chan result, 1)
	done := js.FuncOf(func(_ js.Value, args []js.Value) any {
		c <- result{args[0].String(), args[1].String()}
		return nil
	})
	defer done.Release()
	js.Global().Get("lunaria").Call("pickFolder", isWritable, done)
	r := <-c
	if r.message != "" {
		return "", errors.New(r.message)
	}
	return r.path, nil
}

func pickImages(string) ([]string, error) {
	return pickFiles(".png,.jpg,.jpeg,.webp,.gif", true)
}

func pickArchive(string) (string, []byte, error) {
	paths, err := pickFiles(".zip,.tgz,.gz", false)
	if err != nil || len(paths) == 0 {
		return "", nil, err
	}
	data, err := os.ReadFile(paths[0])
	return filepath.Base(paths[0]), data, errors.Join(err, os.Remove(paths[0])) // 不占著記憶體
}

// pickFiles 由畫面選檔並放進暫存資料夾，回傳路徑。
func pickFiles(accept string, isMultiple bool) ([]string, error) {
	type result struct {
		paths   []string
		message string
	}
	c := make(chan result, 1)
	done := js.FuncOf(func(_ js.Value, args []js.Value) any {
		paths := make([]string, args[0].Length())
		for i := range paths {
			paths[i] = args[0].Index(i).String()
		}
		c <- result{paths, args[1].String()}
		return nil
	})
	defer done.Release()
	js.Global().Get("lunaria").Call("pickFiles", accept, isMultiple, done)
	r := <-c
	if r.message != "" {
		return nil, errors.New(r.message)
	}
	return r.paths, nil
}
