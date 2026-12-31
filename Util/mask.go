package util

import (
	"math/rand"
	"strings"
	"time"
	"unicode"
)

// MaskSymbol 是局部打码使用的替换字符。
const MaskSymbol = "？"

// DefaultMaskRatio 为规范规定的固定打码比例（60%）。
const DefaultMaskRatio = 0.60

// isMaskableRune 判断某个字符是否属于“汉字/字母”打码字符集。
// 数字、标点、空格、特殊符号、emoji 等一律不替换，原样保留。
func isMaskableRune(r rune) bool {
	if unicode.IsLetter(r) {
		return true
	}
	// 汉字（CJK 统一表意文字等）在 Go 中属于 unicode.IsLetter 覆盖范围；
	// 额外覆盖 CJK 扩展区以防万一。
	if unicode.Is(unicode.Han, r) {
		return true
	}
	return false
}

// MaskText 按给定比例，把文本中的汉字/字母随机替换为 MaskSymbol。
//   - ratio 取值 (0,1]；<=0 时使用 DefaultMaskRatio。
//   - 替换字符与被替换字符一一对应，文本 rune 长度不变。
//   - 数字、标点、空白、特殊符号、emoji 原样保留。
//   - rng 为 nil 时使用基于当前时间的随机源。
//
// 注意：打码结果应在写入时固定一次并落库，不要在展示层重复计算，
// 否则每次呈现会不一致，也不利于申诉复核对照。
func MaskText(text string, ratio float64, rng *rand.Rand) string {
	if ratio <= 0 {
		ratio = DefaultMaskRatio
	}
	if ratio > 1 {
		ratio = 1
	}
	if rng == nil {
		rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}

	runes := []rune(text)

	// 收集所有可打码字符的下标，按比例确定要打码的数量。
	maskable := make([]int, 0, len(runes))
	for i, r := range runes {
		if isMaskableRune(r) {
			maskable = append(maskable, i)
		}
	}
	if len(maskable) == 0 {
		return text
	}

	count := int(float64(len(maskable))*ratio + 0.5)
	if count > len(maskable) {
		count = len(maskable)
	}
	if count < 0 {
		count = 0
	}

	// 随机打乱可打码下标，取前 count 个替换，保证分布均匀。
	rng.Shuffle(len(maskable), func(i, j int) {
		maskable[i], maskable[j] = maskable[j], maskable[i]
	})

	var b strings.Builder
	maskSet := make(map[int]struct{}, count)
	for _, idx := range maskable[:count] {
		maskSet[idx] = struct{}{}
	}
	for i, r := range runes {
		if _, ok := maskSet[i]; ok {
			b.WriteString(MaskSymbol)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
