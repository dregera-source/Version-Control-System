package ids

import (
	"bytes"
	"crypto/rand"
	"regexp"
	"testing"
	"time"
)

func TestFormat(t *testing.T) {
	id := New("prj")
	if !regexp.MustCompile(`^prj_[0-7][0-9a-hjkmnp-tv-z]{25}$`).MatchString(id) {
		t.Fatalf("неожиданный формат: %q", id)
	}
	if !Valid("prj", id) {
		t.Fatalf("Valid(%q) = false", id)
	}
}

func TestSortedByTime(t *testing.T) {
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	prev := ""
	for i := range 100 {
		id, err := NewAt("prj", base.Add(time.Duration(i)*time.Millisecond), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		if id <= prev {
			t.Fatalf("порядок нарушен: %q после %q", id, prev)
		}
		prev = id
	}
}

func TestVersionBits(t *testing.T) {
	// Нулевая случайность: в теле должны остаться только время, версия и вариант.
	id, err := NewAt("src", time.UnixMilli(0), bytes.NewReader(make([]byte, 10)))
	if err != nil {
		t.Fatal(err)
	}
	// Время 0, версия 0111 в битах 48–51, вариант 10 в битах 64–65. С двумя
	// ведущими нулевыми битами версия попадает в 11-й символ (01110 = "e"),
	// вариант — в 14-й (01000 = "8").
	const want = "src_0000000000e008000000000000"
	if id != want {
		t.Fatalf("NewAt = %q, ожидалось %q", id, want)
	}
	if !Valid("src", id) {
		t.Fatalf("Valid(%q) = false", id)
	}
}

// TestMonotonicSameMillisecond — регрессия: проекты, созданные в одну
// миллисекунду, выдавались в списке в случайном порядке.
func TestMonotonicSameMillisecond(t *testing.T) {
	frozen := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	g := NewGenerator(func() time.Time { return frozen }, rand.Reader)
	prev := ""
	for range 10000 {
		id, err := g.Next("prj")
		if err != nil {
			t.Fatal(err)
		}
		if id <= prev {
			t.Fatalf("порядок нарушен: %q после %q", id, prev)
		}
		if !Valid("prj", id) {
			t.Fatalf("Valid(%q) = false", id)
		}
		prev = id
	}
}

func TestMonotonicClockBackwards(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	g := NewGenerator(func() time.Time { return now }, rand.Reader)
	first, _ := g.Next("prj")
	now = now.Add(-time.Second) // часы ушли назад
	second, _ := g.Next("prj")
	if second <= first {
		t.Fatalf("после отката часов порядок нарушен: %q после %q", second, first)
	}
}

func TestIncrementOverflow(t *testing.T) {
	// Все 74 случайных бита — единицы: следующий шаг переполняет их.
	var b [16]byte
	b[6], b[7], b[8] = 0x7f, 0xff, 0xbf
	for i := 9; i < 16; i++ {
		b[i] = 0xff
	}
	if !increment(&b) {
		t.Fatal("ожидалось переполнение")
	}
	if b[6] != 0x70 || b[7] != 0 || b[8] != 0x80 || b[15] != 0 {
		t.Fatalf("после переполнения биты версии и варианта не сохранились: % x", b)
	}
	g := NewGenerator(func() time.Time { return time.UnixMilli(1000) }, rand.Reader)
	g.lastMS, g.last = 1000, [16]byte{6: 0x7f, 7: 0xff, 8: 0xbf, 9: 0xff, 10: 0xff, 11: 0xff, 12: 0xff, 13: 0xff, 14: 0xff, 15: 0xff}
	if _, err := g.Next("prj"); err != nil || g.lastMS != 1001 {
		t.Fatalf("при переполнении ожидался переход на следующую миллисекунду, lastMS = %d, err = %v", g.lastMS, err)
	}
}

func TestUnique(t *testing.T) {
	seen := make(map[string]bool, 10000)
	for range 10000 {
		id := New("req")
		if seen[id] {
			t.Fatalf("повтор: %q", id)
		}
		seen[id] = true
	}
}

func TestInvalid(t *testing.T) {
	cases := []struct{ prefix, id string }{
		{"prj", ""},
		{"prj", "src_00000000000000000000000000"},
		{"prj", "prj_0000000000000000000000000"},  // 25 символов
		{"prj", "prj_0000000000000000000000000i"}, // i не входит в алфавит
		{"prj", "prj_80000000000000000000000000"}, // переполнение первого символа
	}
	for _, c := range cases {
		if Valid(c.prefix, c.id) {
			t.Errorf("Valid(%q, %q) = true", c.prefix, c.id)
		}
	}
	if _, err := NewAt("Bad", time.Now(), rand.Reader); err == nil {
		t.Error("ожидалась ошибка для префикса с заглавной буквой")
	}
}
