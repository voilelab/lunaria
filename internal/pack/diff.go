package pack

import (
	"slices"
	"strings"
)

// Hunk 是一處差異。
type Hunk struct {
	Heading string `json:"heading"` // 所在的步驟或段落
	Mine    string `json:"mine"`
	Theirs  string `json:"theirs"`
}

const maxDiffCells = 4_000_000

// diff 逐行比較兩份內容。
func diff(mine, theirs string) []Hunk {
	a, b := strings.Split(mine, "\n"), strings.Split(theirs, "\n")
	start := 0
	for start < len(a) && start < len(b) && a[start] == b[start] {
		start++
	}
	end := 0
	for end < len(a)-start && end < len(b)-start && a[len(a)-1-end] == b[len(b)-1-end] {
		end++
	}
	x, y := a[start:len(a)-end], b[start:len(b)-end]

	var out []Hunk
	add := func(i, j, i2, j2 int) {
		if i == i2 && j == j2 {
			return
		}
		heading := headingAt(a, start+i)
		if i == i2 { // 整段都是新增的，用新版的標題
			heading = headingAt(b, start+j)
		}
		out = append(out, Hunk{heading, join(x[i:i2]), join(y[j:j2])})
	}
	if len(x)*len(y) > maxDiffCells { // 差異太大，不逐行比較
		add(0, 0, len(x), len(y))
		return out
	}
	// lcs[i][j] 是 x[i:] 與 y[j:] 的最長共同行數
	lcs := make([][]int32, len(x)+1)
	for i := range lcs {
		lcs[i] = make([]int32, len(y)+1)
	}
	for i := len(x) - 1; i >= 0; i-- {
		for j := len(y) - 1; j >= 0; j-- {
			if x[i] == y[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	i, j, fromI, fromJ := 0, 0, 0, 0
	for i < len(x) && j < len(y) {
		switch {
		case x[i] == y[j]:
			add(fromI, fromJ, i, j)
			i, j = i+1, j+1
			fromI, fromJ = i, j
		case lcs[i+1][j] >= lcs[i][j+1]:
			i++
		default:
			j++
		}
	}
	add(fromI, fromJ, len(x), len(y))
	return out
}

func join(lines []string) string { return strings.Trim(strings.Join(lines, "\n"), "\r\n") }

// headingAt 找出某一行所在的標題。
func headingAt(lines []string, at int) string {
	for _, line := range slices.Backward(lines[:min(at+1, len(lines))]) {
		if strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "### ") {
			return strings.TrimSpace(strings.TrimLeft(line, "#"))
		}
	}
	return ""
}
