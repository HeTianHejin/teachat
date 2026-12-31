package util

import (
	"math/rand"
	"testing"
)

func TestMaskTextPreservesLength(t *testing.T) {
	src := "白如少女的屁股"
	for seed := int64(0); seed < 20; seed++ {
		rng := rand.New(rand.NewSource(seed))
		got := MaskText(src, DefaultMaskRatio, rng)
		if len([]rune(got)) != len([]rune(src)) {
			t.Fatalf("seed %d: rune length = %d, want %d (%q)", seed, len([]rune(got)), len([]rune(src)), got)
		}
	}
}

func TestMaskTextOnlyMasksLettersAndHan(t *testing.T) {
	// 数字、标点、空格、特殊符号应原样保留。
	src := "白如少女的屁股，2024！ok ok @#$"
	rng := rand.New(rand.NewSource(42))
	got := MaskText(src, 1.0, rng) // 100% 打码所有可打码字符

	// 逐 rune 对照：原字符是字母/汉字则应为 MaskSymbol，否则应与原字符一致。
	srcRunes := []rune(src)
	gotRunes := []rune(got)
	for i, r := range srcRunes {
		if isMaskableRune(r) {
			if string(gotRunes[i]) != MaskSymbol {
				t.Fatalf("rune %q at %d should be masked, got %q", r, i, gotRunes[i])
			}
		} else {
			if gotRunes[i] != r {
				t.Fatalf("non-maskable rune %q at %d changed to %q", r, i, gotRunes[i])
			}
		}
	}
}

func TestMaskTextRatioApproximately(t *testing.T) {
	// 30 个汉字，60% 应打码 18 个（四舍五入）。
	src := "一二三四五六七八九十十一十二十三十四十五十六十七十八十九二十"
	// 上面共 30 个可打码字符。
	rng := rand.New(rand.NewSource(7))
	got := MaskText(src, DefaultMaskRatio, rng)

	masked := 0
	for _, r := range got {
		if string(r) == MaskSymbol {
			masked++
		}
	}
	if masked != 18 {
		t.Fatalf("masked count = %d, want 18", masked)
	}
}

func TestMaskTextNoMaskableChars(t *testing.T) {
	src := "12345 !!! ???"
	rng := rand.New(rand.NewSource(1))
	if got := MaskText(src, DefaultMaskRatio, rng); got != src {
		t.Fatalf("expected unchanged %q, got %q", src, got)
	}
}

func TestMaskTextFixedOnceDeterministicGivenSeed(t *testing.T) {
	// 相同种子应得到相同结果，便于复现与复核。
	src := "白如少女的屁股"
	a := MaskText(src, DefaultMaskRatio, rand.New(rand.NewSource(99)))
	b := MaskText(src, DefaultMaskRatio, rand.New(rand.NewSource(99)))
	if a != b {
		t.Fatalf("same seed should produce same result: %q vs %q", a, b)
	}
	if a == src {
		t.Fatalf("expected masking to change text")
	}
}
