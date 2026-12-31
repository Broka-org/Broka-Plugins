package forum

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Members supply 32 x 40 monochrome samples, never a font program. We emit a
// bounded TrueType with no instructions, external references or hinting.
type inkSample struct {
	code int
	form string
	bits []byte
}

func validateInk(data []byte) []inkSample {
	var glyphs map[string]string
	if json.Unmarshal(data, &glyphs) != nil || len(glyphs) < 1 || len(glyphs) > 512 {
		invalid()
	}
	list := []inkSample{}
	contours := 0
	for key, v := range glyphs {
		k, form, _ := strings.Cut(key, ":")
		n, e := strconv.Atoi(k)
		if e != nil || n < 33 || n > 0xffef || !unicode.IsGraphic(rune(n)) || strconv.Itoa(n) != k || key != k && form == "" {
			invalid()
		}
		if form != "" {
			allowed(form, []string{"init", "medi", "fina"})
			if glyphs[k] == "" {
				invalid()
			}
		}
		bits, e := base64.StdEncoding.DecodeString(v)
		if e != nil || len(bits) != 160 || !slices.ContainsFunc(bits, func(x byte) bool { return x != 0 }) {
			invalid()
		}
		// Reject excessively fragmented masks before they can be stored.
		prev := false
		for i := 0; i < 32*40; i++ {
			on := bits[i/8]&(128>>uint(i%8)) != 0
			if on && (!prev || i%32 == 0) {
				contours++
			}
			prev = on
		}
		if contours > 60000 {
			invalid()
		}
		list = append(list, inkSample{n, form, bits})
	}
	slices.SortFunc(list, func(a, b inkSample) int {
		if a.code != b.code {
			return a.code - b.code
		}
		return strings.Compare(a.form, b.form)
	})
	return list
}

type inkBuffer []byte

func (b *inkBuffer) u(x ...int) {
	for _, n := range x {
		*b = binary.BigEndian.AppendUint16(*b, uint16(n))
	}
}
func (b *inkBuffer) d(x ...int) {
	for _, n := range x {
		*b = binary.BigEndian.AppendUint32(*b, uint32(n))
	}
}
func (b *inkBuffer) tag(s string) { *b = append(*b, s...) }
func (b *inkBuffer) pad() {
	for len(*b)%4 != 0 {
		*b = append(*b, 0)
	}
}
func (b inkBuffer) sum() uint32 {
	var v uint32
	for len(b) >= 4 {
		v += binary.BigEndian.Uint32(b)
		b = b[4:]
	}
	return v
}
func inkGlyph(g inkSample) (inkBuffer, int, int) {
	type pt struct{ x, y int }
	var ps []pt
	minX, minY, maxX, maxY := 768, 768, 0, -192
	black := func(i int) bool { return g.bits[i/8]&(128>>uint(i%8)) != 0 }
	for y := 0; y < 40; y++ {
		for x := 0; x < 32; {
			if !black(32*y + x) {
				x++
				continue
			}
			a := 24 * x
			for x < 32 && black(32*y+x) {
				x++
			}
			b := 24 * x
			top := 768 - y*24
			bottom := top - 24
			minX = min(a, minX)
			maxX = max(maxX, b)
			minY = min(minY, bottom)
			maxY = max(maxY, top)
			ps = append(ps, pt{a, top}, pt{b, top}, pt{b, bottom}, pt{a, bottom})
		}
	}
	var buf inkBuffer
	buf.u(len(ps)/4, minX, minY, maxX, maxY)
	for i := 3; i < len(ps); i += 4 {
		buf.u(i)
	}
	buf.u(0)
	for range ps {
		buf = append(buf, 1)
	}
	last := 0
	for _, p := range ps {
		buf.u(p.x - last)
		last = p.x
	}
	last = 0
	for _, p := range ps {
		buf.u(p.y - last)
		last = p.y
	}
	buf.pad()
	width := min(824, maxX-minX+70)
	if unicode.Is(unicode.Arabic, rune(g.code)) {
		width = maxX - minX
	}
	return buf, width, len(ps)
}

// OpenType Arabic shaping. The shaper selects the joining form for each
// character. A missing form keeps the sample for the base character.
func inkShapes(forms map[string][][2]int) inkBuffer {
	var tags []string
	for _, tag := range []string{"fina", "init", "medi"} {
		if len(forms[tag]) > 0 {
			tags = append(tags, tag)
		}
	}
	n := len(tags)
	if n == 0 {
		return nil
	}
	var buf, script, features, lookup, sub inkBuffer
	script.u(1)
	script.tag("arab")
	script.u(8, 4, 0, 0, 65535, n)
	features.u(n)
	lookup.u(n)
	for i, tag := range tags {
		script.u(i)
		features.tag(tag)
		features.u(2 + 6*n + 6*i)
	}
	for i, tag := range tags {
		features.u(0, 1, i)
		lookup.u(2 + n*2 + len(sub))
		a := forms[tag]
		sub.u(1, 0, 1, 8, 2, 6+len(a)*2, len(a))
		for _, pair := range a {
			sub.u(pair[1])
		}
		sub.u(1, len(a))
		for _, pair := range a {
			sub.u(pair[0])
		}
	}
	buf.d(0x10000)
	buf.u(10, 10+len(script), 10+len(script)+len(features))
	for _, b := range []inkBuffer{script, features, lookup, sub} {
		buf = append(buf, b...)
	}
	return buf
}
func inkFont(data []byte) []byte {
	glyphs := validateInk(data)
	n := len(glyphs) + 1
	var glyf, loca, hmtx, cmap, head, hhea, os2, maxp, name, post, segments inkBuffer
	loca.d(0)
	hmtx.u(512, 0)
	shapes := map[string][][2]int{}
	maxPoints, base := 0, 0
	for i, g := range glyphs {
		loca.d(len(glyf))
		buf, width, points := inkGlyph(g)
		glyf = append(glyf, buf...)
		hmtx.u(width, 0)
		maxPoints = max(maxPoints, points)
		if g.form == "" {
			base = i + 1
			segments.d(g.code, g.code, base)
		} else {
			shapes[g.form] = append(shapes[g.form], [2]int{base, i + 1})
		}
	}
	loca.d(len(glyf))
	cmap.u(0, 1, 3, 10)
	cmap.d(12)
	cmap.u(12, 0)
	cmap.d(16+len(segments), 0, len(segments)/12)
	cmap = append(cmap, segments...)
	head.d(65536, 65536, 0, 0x5F0F3CF5)
	head.u(1, 1024)
	head.d(0, 0, 0, 0)
	head.u(0, -192, 768, 768, 0, 8, 2, 1, 0)
	hhea.d(65536)
	hhea.u(830, -194, 90, 824, 0, 0, 768, 1, 0, 0, 0, 0, 0, 0, 0, n)
	maxp.d(65536)
	maxp.u(n, maxPoints, maxPoints/4, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0)
	post.d(0x30000, 0)
	post.u(-90, 42)
	post.d(0, 0, 0, 0, 0)
	os2.u(0, 550, 400, 5, 0, 650, 600, 0, 75, 650, 600, 0, 350, 55, 260, 0)
	os2 = append(os2, make([]byte, 10)...)
	os2.d(1<<13|1, 0, 0, 0)
	os2.tag("BRKA")
	os2.u(64, glyphs[0].code, glyphs[n-2].code, 830, -194, 90, 830, 194)
	var strings16 inkBuffer
	name.u(0, 6, 78)
	for i, s := range []string{"Broka Ink", "Regular", "Broka Ink Regular", "Broka Ink", "Version 1.0", "BrokaInk-Regular"} {
		name.u(3, 1, 1033, i+1, len(s)*2, len(strings16))
		for _, r := range s {
			strings16.u(int(r))
		}
	}
	name = append(name, strings16...)
	tabs := map[string]inkBuffer{"OS/2": os2, "cmap": cmap, "glyf": glyf, "head": head, "hhea": hhea, "hmtx": hmtx, "loca": loca, "maxp": maxp, "name": name, "post": post}
	if shape := inkShapes(shapes); shape != nil {
		tabs["GSUB"] = shape
	}
	keys := []string{}
	for k := range tabs {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var dir, body inkBuffer
	dir.d(65536)
	dir.u(len(keys), 128, 3, 16*len(keys)-128)
	off := 0
	for _, k := range keys {
		tab := tabs[k]
		size := len(tab)
		tab.pad()
		pos := 12 + 16*len(keys) + len(body)
		if k == "head" {
			off = pos + 8
		}
		dir.tag(k)
		dir.d(int(tab.sum()), pos, size)
		body = append(body, tab...)
	}
	file := append(dir, body...)
	binary.BigEndian.PutUint32(file[off:], 0xB1B0AFBA-file.sum())
	return file
}
