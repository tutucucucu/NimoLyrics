package lyrics

import (
	"sort"
	"strings"
)

type Precision string

const (
	Plain        Precision = "plain"
	LineSync     Precision = "line"
	WordSync     Precision = "word"
	SyllableSync Precision = "syllable"
)

// Times are milliseconds from the start of the track. -1 means unknown.
type Syllable struct {
	Text  string `json:"text"`
	Start int64  `json:"start"`
	End   int64  `json:"end"`
}
type Word struct {
	Text      string     `json:"text"`
	Start     int64      `json:"start"`
	End       int64      `json:"end"`
	Syllables []Syllable `json:"syllables,omitempty"`
}
type Line struct {
	Text  string `json:"text"`
	Start int64  `json:"start"`
	End   int64  `json:"end"`
	Words []Word `json:"words,omitempty"`
}
type Credit struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}
type Document struct {
	Lines     []Line    `json:"lines"`
	Precision Precision `json:"precision"`
	Provider  string    `json:"provider"`
	SourceURL string    `json:"sourceUrl,omitempty"`
	Credits   []Credit  `json:"credits,omitempty"`
}

func Active(lines []Line, pos int64) int {
	return sort.Search(len(lines), func(i int) bool { return lines[i].Start > pos }) - 1
}
func finish(lines []Line, duration int64) []Line {
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].Start < lines[j].Start })
	for i := range lines {
		if lines[i].End <= lines[i].Start {
			if i+1 < len(lines) {
				lines[i].End = lines[i+1].Start
			} else if duration > lines[i].Start {
				lines[i].End = duration
			}
		}
		for j := range lines[i].Words {
			w := &lines[i].Words[j]
			if w.End <= w.Start {
				if j+1 < len(lines[i].Words) {
					w.End = lines[i].Words[j+1].Start
				} else {
					w.End = lines[i].End
				}
			}
			for k := range w.Syllables {
				s := &w.Syllables[k]
				if s.End <= s.Start {
					if k+1 < len(w.Syllables) {
						s.End = w.Syllables[k+1].Start
					} else {
						s.End = w.End
					}
				}
			}
		}
	}
	return lines
}
func plainDoc(s string) Document {
	d := Document{Precision: Plain}
	for _, v := range strings.Split(strings.TrimSpace(s), "\n") {
		if strings.TrimSpace(v) != "" {
			d.Lines = append(d.Lines, Line{Text: strings.TrimSpace(v), Start: -1, End: -1})
		}
	}
	return d
}
