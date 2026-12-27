package lunavault

import (
	"regexp"
	"strings"
)

// Arcanum 是標準大阿卡納的牌身分。
type Arcanum struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

var majorArcana = []struct {
	Arcanum
	aliases []string
}{
	{Arcanum{"fool", "愚者"}, []string{"愚人"}},
	{Arcanum{"magician", "魔術師"}, []string{"magus"}},
	{Arcanum{"priestess", "女祭司"}, []string{"女教皇", "high priestess", "popess", "papess"}},
	{Arcanum{"empress", "皇后"}, nil},
	{Arcanum{"emperor", "皇帝"}, nil},
	{Arcanum{"hierophant", "教皇"}, []string{"pope"}},
	{Arcanum{"lovers", "戀人"}, []string{"lover"}},
	{Arcanum{"chariot", "戰車"}, nil},
	{Arcanum{"strength", "力量"}, []string{"lust", "force"}},
	{Arcanum{"hermit", "隱者"}, nil},
	{Arcanum{"wheel", "命運之輪"}, []string{"wheel of fortune", "fortune"}},
	{Arcanum{"justice", "正義"}, []string{"adjustment"}},
	{Arcanum{"hanged", "吊人"}, []string{"倒吊人", "hanged man"}},
	{Arcanum{"death", "死神"}, []string{"無名牌（死神）", "無名牌"}},
	{Arcanum{"temperance", "節制"}, []string{"art"}},
	{Arcanum{"devil", "惡魔"}, nil},
	{Arcanum{"tower", "高塔"}, []string{"塔"}},
	{Arcanum{"star", "星星"}, nil},
	{Arcanum{"moon", "月亮"}, nil},
	{Arcanum{"sun", "太陽"}, nil},
	{Arcanum{"judgement", "審判"}, []string{"judgment", "aeon"}},
	{Arcanum{"world", "世界"}, []string{"universe"}},
}

// MajorArcana 依偉特順序列出大阿卡納。
func MajorArcana() []Arcanum {
	out := make([]Arcanum, len(majorArcana))
	for i, a := range majorArcana {
		out[i] = a.Arcanum
	}
	return out
}

func isMajor(key string) bool { return arcanumName(key) != key }

func arcanumName(key string) string {
	for _, a := range majorArcana {
		if a.Key == key {
			return a.Name
		}
	}
	return key
}

var namePrefix = regexp.MustCompile(`^[\s\d._-]+`)

// guessArcanum 由牌名辨識大阿卡納，認不出來時為空字串。
func guessArcanum(name string) string {
	name = strings.ToLower(strings.TrimSpace(strings.NewReplacer("_", " ", "-", " ").Replace(namePrefix.ReplaceAllString(name, ""))))
	name = strings.TrimPrefix(name, "the ")
	for _, a := range majorArcana {
		if name == a.Key || name == a.Name {
			return a.Key
		}
		for _, alias := range a.aliases {
			if name == alias {
				return a.Key
			}
		}
	}
	return ""
}
