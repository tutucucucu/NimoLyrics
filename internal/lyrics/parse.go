package lyrics

import (
	"encoding/xml"
	"errors"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
)

const maxText = 256 << 10

var lrcStamp = regexp.MustCompile(`\[(\d{1,3}):(\d{2})(?:[.:](\d{1,3}))?\]`)
var enhancedStamp = regexp.MustCompile(`<(\d{1,3}):(\d{2})(?:[.:](\d{1,3}))?>`)
var offsetTag = regexp.MustCompile(`(?i)\[offset:([+-]?\d{1,9})\]`)
var qLine = regexp.MustCompile(`^\[(\d{1,9}),(\d{1,9})\]`)
var qWord = regexp.MustCompile(`\((\d{1,9}),(\d{1,9})\)`)

func number(s string) int64 { v, _ := strconv.ParseInt(s, 10, 64); return v }
func stamp(m []string) int64 {
	if number(m[2]) >= 60 {
		return -1
	}
	f := m[3]
	for len(f) < 3 {
		f += "0"
	}
	return number(m[1])*60000 + number(m[2])*1000 + number(f)
}

// Parse detects the supported formats for user-provided lyrics.
func Parse(s string, duration int64) (Document, error) {
	t := strings.TrimSpace(s)
	if strings.Contains(t, "<QrcInfos") || strings.Contains(t, "<Lyric_1") {
		return ParseQRC(s, duration)
	}
	if strings.HasPrefix(t, "<") {
		return ParseTTML(s, duration)
	}
	for _, line := range strings.Split(t, "\n") {
		if qLine.MatchString(strings.TrimSpace(line)) {
			return ParseQRC(s, duration)
		}
	}
	return ParseLRC(s, duration)
}
func ParseLRC(s string, duration int64) (Document, error) {
	if len(s) > maxText {
		return Document{}, errors.New("lyrics too large")
	}
	shift := int64(0)
	if m := offsetTag.FindStringSubmatch(s); m != nil {
		shift = number(m[1])
	}
	d := Document{Precision: LineSync}
	for _, raw := range strings.Split(s, "\n") {
		ms := lrcStamp.FindAllStringSubmatch(raw, -1)
		if len(ms) == 0 {
			continue
		}
		body := lrcStamp.ReplaceAllString(raw, "")
		marks := enhancedStamp.FindAllStringSubmatchIndex(body, -1)
		text := strings.TrimSpace(enhancedStamp.ReplaceAllString(body, ""))
		for _, m := range ms {
			start := stamp(m)
			if start < 0 {
				continue
			}
			start -= shift
			if start < 0 {
				start = 0
			}
			line := Line{Text: text, Start: start, End: -1}
			if len(marks) > 0 {
				for i, x := range marks {
					sub := enhancedStamp.FindStringSubmatch(body[x[0]:x[1]])
					t := stamp(sub) - shift
					end := int64(-1)
					stop := len(body)
					if i+1 < len(marks) {
						stop = marks[i+1][0]
						y := marks[i+1]
						end = stamp(enhancedStamp.FindStringSubmatch(body[y[0]:y[1]])) - shift
					}
					part := body[x[1]:stop]
					if t >= 0 && part != "" {
						line.Words = append(line.Words, Word{Text: part, Start: t, End: end})
					}
				}
				if len(line.Words) > 0 {
					d.Precision = WordSync
				}
			}
			d.Lines = append(d.Lines, line)
		}
	}
	if len(d.Lines) == 0 {
		return plainDoc(s), nil
	}
	d.Lines = finish(d.Lines, duration)
	return d, nil
}
func ParseQRC(s string, duration int64) (Document, error) {
	if len(s) > maxText {
		return Document{}, errors.New("lyrics too large")
	}
	if strings.HasPrefix(strings.TrimSpace(s), "<") {
		dec := xml.NewDecoder(strings.NewReader(s))
		found := false
		for {
			tok, e := dec.Token()
			if e == io.EOF {
				break
			}
			if e != nil {
				return Document{}, e
			}
			if el, ok := tok.(xml.StartElement); ok && el.Name.Local == "Lyric_1" {
				for _, a := range el.Attr {
					if a.Name.Local == "LyricContent" {
						s = a.Value
						found = true
					}
				}
			}
		}
		if !found {
			return Document{}, errors.New("missing QRC content")
		}
	}
	d := Document{Precision: WordSync}
	shift := int64(0)
	if m := offsetTag.FindStringSubmatch(s); m != nil {
		shift = number(m[1])
	}
	for _, raw := range strings.Split(s, "\n") {
		raw = strings.TrimSpace(raw)
		h := qLine.FindStringSubmatch(raw)
		if h == nil {
			continue
		}
		start := number(h[1]) - shift
		if start < 0 {
			start = 0
		}
		line := Line{Start: start, End: start + number(h[2])}
		body := raw[len(h[0]):]
		last := 0
		for _, m := range qWord.FindAllStringSubmatchIndex(body, -1) {
			text := body[last:m[0]]
			at := number(body[m[2]:m[3]]) - shift
			dur := number(body[m[4]:m[5]])
			if at < 0 {
				at = 0
			}
			if text != "" {
				line.Words = append(line.Words, Word{Text: text, Start: at, End: at + dur})
				line.Text += text
			}
			last = m[1]
		}
		line.Text += body[last:]
		if strings.TrimSpace(line.Text) != "" {
			d.Lines = append(d.Lines, line)
		}
	}
	if len(d.Lines) == 0 {
		return Document{}, errors.New("no QRC lines")
	}
	d.Lines = finish(d.Lines, duration)
	return d, nil
}

// parseTime accepts clock times and second/millisecond offsets used by music TTML.
func parseTime(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return -1
	}
	if strings.HasSuffix(s, "ms") {
		v, e := strconv.ParseFloat(strings.TrimSuffix(s, "ms"), 64)
		if e != nil || v < 0 || v > 1e12 {
			return -1
		}
		return int64(math.Round(v))
	}
	s = strings.TrimSuffix(s, "s")
	parts := strings.Split(s, ":")
	if len(parts) > 3 {
		return -1
	}
	total := 0.0
	for _, p := range parts {
		v, e := strconv.ParseFloat(p, 64)
		if e != nil || v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			return -1
		}
		total = total*60 + v
	}
	if total > 1e9 {
		return -1
	}
	return int64(math.Round(total * 1000))
}
func attr(el xml.StartElement, key string) string {
	for _, a := range el.Attr {
		if a.Name.Local == key {
			return a.Value
		}
	}
	return ""
}

// ParseTTML reads music TTML with absolute span times, preserving whitespace.
// XML external entities are not resolved by encoding/xml.
func ParseTTML(s string, duration int64) (Document, error) {
	if len(s) > maxText {
		return Document{}, errors.New("lyrics too large")
	}
	dec := xml.NewDecoder(strings.NewReader(s))
	d := Document{Precision: LineSync}
	var line *Line
	depth := 0
	pDepth := 0
	type span struct {
		depth      int
		start, end int64
		text       strings.Builder
		nested     bool
	}
	var spans []*span
	for {
		tok, e := dec.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return Document{}, e
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth > 64 {
				return Document{}, errors.New("TTML nesting too deep")
			}
			if t.Name.Local == "p" && line == nil {
				line = &Line{Start: parseTime(attr(t, "begin")), End: parseTime(attr(t, "end"))}
				pDepth = depth
				if line.Start < 0 {
					line.Start = 0
				}
			} else if line != nil && t.Name.Local == "span" {
				if len(spans) > 0 {
					spans[len(spans)-1].nested = true
				}
				spans = append(spans, &span{depth: depth, start: parseTime(attr(t, "begin")), end: parseTime(attr(t, "end"))})
			} else if line != nil && t.Name.Local == "br" {
				line.Text += "\n"
			}
		case xml.CharData:
			if line != nil {
				text := string(t)
				line.Text += text
				if len(spans) > 0 {
					spans[len(spans)-1].text.WriteString(text)
				}
			}
		case xml.EndElement:
			if line != nil && len(spans) > 0 && spans[len(spans)-1].depth == depth {
				sp := spans[len(spans)-1]
				spans = spans[:len(spans)-1]
				if sp.start >= 0 && !sp.nested && strings.TrimSpace(sp.text.String()) != "" {
					end := sp.end
					if end < sp.start {
						end = -1
					}
					syl := Syllable{Text: sp.text.String(), Start: sp.start, End: end}
					// Adjacent syllables without whitespace belong to the same word.
					if n := len(line.Words); n > 0 && !strings.HasSuffix(line.Words[n-1].Text, " ") && !strings.HasSuffix(line.Words[n-1].Text, "\n") {
						w := &line.Words[n-1]
						w.Text += syl.Text
						w.End = syl.End
						w.Syllables = append(w.Syllables, syl)
					} else {
						line.Words = append(line.Words, Word{Text: syl.Text, Start: syl.Start, End: syl.End, Syllables: []Syllable{syl}})
					}
				}
			}
			if line != nil && t.Name.Local == "p" && depth == pDepth {
				line.Text = strings.TrimSpace(line.Text)
				var timedText strings.Builder
				for _, w := range line.Words {
					timedText.WriteString(w.Text)
				}
				// Preserve untimed punctuation and text in the line renderer.
				if strings.Join(strings.Fields(timedText.String()), " ") != strings.Join(strings.Fields(line.Text), " ") {
					line.Words = nil
				}
				if len(line.Words) > 0 {
					d.Precision = SyllableSync
				}
				if line.Text != "" {
					d.Lines = append(d.Lines, *line)
				}
				line = nil
				spans = nil
			}
			depth--
		}
	}
	if len(d.Lines) == 0 {
		return Document{}, errors.New("no TTML lines")
	}
	d.Lines = finish(d.Lines, duration)
	return d, nil
}
