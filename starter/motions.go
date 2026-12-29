package starter

import (
	"embed"
	"encoding/json"
	"slices"
	"sync"

	"github.com/voilelab/lunaria/motion"
	"github.com/voilelab/lunaria/util/safefs"
)

//go:embed motions/*.json
var motionFiles embed.FS

// Motions 回傳內建的講解動畫。
var Motions = sync.OnceValue(func() *motion.Library {
	l, _ := motion.Scan(motionFiles)
	return l
})

// 以前建立 Vault 時會複製一份動畫，這是那些檔案的雜湊。之後不再複製，所以不需要更新。
//
//go:embed copied_motions.json
var copiedMotions []byte

var copiedVersions = sync.OnceValue(func() []safefs.Version {
	var out []safefs.Version
	_ = json.Unmarshal(copiedMotions, &out) // 內容固定，由測試檢查
	return out
})

// IsCopiedMotion 判斷 Vault 裡的動畫是不是沒改過的舊複本，是的話應改用內建版本。
func IsCopiedMotion(data []byte) bool {
	return slices.Contains(copiedVersions(), safefs.VersionOf(data))
}
