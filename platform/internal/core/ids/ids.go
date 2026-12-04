// Package ids выпускает идентификаторы сущностей Платформы.
//
// Формат: <префикс>_<26 символов>, например prj_01jfq3w8k9x0c6c1f3r2m4n5p7.
// Тело — UUIDv7 (RFC 9562) в кодировке Crockford base32 строчными буквами,
// поэтому строковый порядок идентификаторов совпадает с порядком создания:
// внутри процесса — строго, между процессами — с точностью до миллисекунды.
package ids

import (
	"crypto/rand"
	"fmt"
	"io"
	"regexp"
	"sync"
	"time"
)

const alphabet = "0123456789abcdefghjkmnpqrstvwxyz"

// bodyLen — длина тела: 128 бит по 5 бит на символ, с ведущими двумя нулевыми битами.
const bodyLen = 26

var prefixRe = regexp.MustCompile(`^[a-z]{2,8}$`)

var defaultGen = NewGenerator(time.Now, rand.Reader)

// New возвращает новый идентификатор с префиксом prefix (2–8 строчных латинских букв).
// Паникует при недопустимом префиксе: префиксы — константы в коде.
func New(prefix string) string {
	id, err := defaultGen.Next(prefix)
	if err != nil {
		panic(err)
	}
	return id
}

// NewAt выпускает идентификатор для момента t, используя случайность из r.
// В отличие от New, не гарантирует порядка внутри одной миллисекунды.
func NewAt(prefix string, t time.Time, r io.Reader) (string, error) {
	if !prefixRe.MatchString(prefix) {
		return "", fmt.Errorf("ids: недопустимый префикс %q", prefix)
	}
	var b [16]byte
	if _, err := io.ReadFull(r, b[6:]); err != nil {
		return "", fmt.Errorf("ids: нет случайных данных: %w", err)
	}
	setTime(&b, uint64(t.UnixMilli()))
	b[6] = 0x70 | b[6]&0x0f // версия 7
	b[8] = 0x80 | b[8]&0x3f // вариант RFC 9562
	return prefix + "_" + encode(b), nil
}

// Generator выпускает строго возрастающие идентификаторы.
//
// Если часы не сдвинулись с прошлого вызова (или отстали), берётся прошлое время,
// а 74 случайных бита прошлого идентификатора увеличиваются на единицу.
// Так строки остаются упорядоченными даже при тысячах вызовов в миллисекунду.
type Generator struct {
	mu     sync.Mutex
	now    func() time.Time
	rand   io.Reader
	lastMS uint64
	last   [16]byte
}

// NewGenerator возвращает генератор с часами now и источником случайности r.
func NewGenerator(now func() time.Time, r io.Reader) *Generator {
	return &Generator{now: now, rand: r}
}

// Next возвращает следующий идентификатор с префиксом prefix.
func (g *Generator) Next(prefix string) (string, error) {
	if !prefixRe.MatchString(prefix) {
		return "", fmt.Errorf("ids: недопустимый префикс %q", prefix)
	}
	g.mu.Lock()
	defer g.mu.Unlock()

	ms := uint64(g.now().UnixMilli())
	var b [16]byte
	if ms > g.lastMS {
		if _, err := io.ReadFull(g.rand, b[6:]); err != nil {
			return "", fmt.Errorf("ids: нет случайных данных: %w", err)
		}
		setTime(&b, ms)
		b[6] = 0x70 | b[6]&0x0f
		b[8] = 0x80 | b[8]&0x3f
	} else {
		b = g.last
		if increment(&b) {
			ms = g.lastMS + 1 // случайная часть исчерпана — занимаем следующую миллисекунду
			setTime(&b, ms)
		} else {
			ms = g.lastMS
		}
	}
	g.lastMS, g.last = ms, b
	return prefix + "_" + encode(b), nil
}

func setTime(b *[16]byte, ms uint64) {
	b[0] = byte(ms >> 40)
	b[1] = byte(ms >> 32)
	b[2] = byte(ms >> 24)
	b[3] = byte(ms >> 16)
	b[4] = byte(ms >> 8)
	b[5] = byte(ms)
}

// increment увеличивает на единицу 74 случайных бита UUIDv7, не трогая биты
// версии (старшая половина b[6]) и варианта (два старших бита b[8]).
// Возвращает true при переполнении; тогда случайная часть обнуляется.
func increment(b *[16]byte) bool {
	for i := 15; i >= 9; i-- {
		b[i]++
		if b[i] != 0 {
			return false
		}
	}
	if low := b[8] & 0x3f; low != 0x3f {
		b[8] = 0x80 | (low + 1)
		return false
	}
	b[8] = 0x80
	if b[7]++; b[7] != 0 {
		return false
	}
	if low := b[6] & 0x0f; low != 0x0f {
		b[6] = 0x70 | (low + 1)
		return false
	}
	b[6] = 0x70
	return true
}

// Valid сообщает, является ли id идентификатором с префиксом prefix.
func Valid(prefix, id string) bool {
	if len(id) != len(prefix)+1+bodyLen || id[:len(prefix)+1] != prefix+"_" {
		return false
	}
	body := id[len(prefix)+1:]
	if body[0] > '7' { // первый символ несёт только 3 значащих бита
		return false
	}
	for i := 0; i < len(body); i++ {
		if indexOf(body[i]) < 0 {
			return false
		}
	}
	return true
}

func encode(b [16]byte) string {
	var out [bodyLen]byte
	for j := range bodyLen {
		var v byte
		for k := range 5 {
			bit := j*5 + k - 2 // позиция в 128-битном числе, старший бит первым
			v <<= 1
			if bit >= 0 && b[bit/8]&(0x80>>(bit%8)) != 0 {
				v |= 1
			}
		}
		out[j] = alphabet[v]
	}
	return string(out[:])
}

func indexOf(c byte) int {
	for i := 0; i < len(alphabet); i++ {
		if alphabet[i] == c {
			return i
		}
	}
	return -1
}
