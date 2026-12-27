package lyrics

import (
	"testing"
)

func TestLRCFormats(t *testing.T) {
	d, e := ParseLRC("[offset:100]\n[00:01.20][00:03.20]Paper sails\n[00:05.00]<00:05.00>Blue <00:05.50>lantern", 8000)
	if e != nil || len(d.Lines) != 3 || d.Precision != WordSync {
		t.Fatalf("%+v %v", d, e)
	}
	if d.Lines[0].Start != 1100 || d.Lines[1].Start != 3100 || d.Lines[2].Words[1].Start != 5400 {
		t.Fatal(d.Lines)
	}
	if Active(d.Lines, 100) != -1 || Active(d.Lines, 3200) != 1 {
		t.Fatal("incorrect active line")
	}
}
func TestTTMLSyllables(t *testing.T) {
	s := `<tt xmlns="http://www.w3.org/ns/ttml"><body><div><p begin="0:01.000" end="0:03.000"><span begin="0:01.000" end="0:01.400">Lan</span><span begin="0:01.400" end="0:01.800">tern </span><span begin="0:02.000" end="0:03.000">glows</span></p></div></body></tt>`
	d, e := ParseTTML(s, 4000)
	if e != nil || len(d.Lines) != 1 || d.Precision != SyllableSync {
		t.Fatalf("%+v %v", d, e)
	}
	if d.Lines[0].Text != "Lantern glows" || len(d.Lines[0].Words) != 2 || len(d.Lines[0].Words[0].Syllables) != 2 {
		t.Fatal(d.Lines)
	}
}
func TestQRCEnvelope(t *testing.T) {
	s := `<QrcInfos><LyricInfo><Lyric_1 LyricContent="[1000,800]Paper (1000,400)sails(1400,400)"/></LyricInfo></QrcInfos>`
	d, e := ParseQRC(s, 3000)
	if e != nil || len(d.Lines) != 1 || d.Lines[0].Text != "Paper sails" || d.Lines[0].Words[1].End != 1800 {
		t.Fatalf("%+v %v", d, e)
	}
}
func TestPlainAndInvalid(t *testing.T) {
	d, e := ParseLRC("An original line\nAnother original line", 0)
	if e != nil || d.Precision != Plain || len(d.Lines) != 2 {
		t.Fatal(d, e)
	}
	if _, e = ParseTTML("<tt><p>", 0); e == nil {
		t.Fatal("accepted malformed XML")
	}
	if _, e = ParseQRC("<QrcInfos/>", 0); e == nil {
		t.Fatal("accepted missing QRC")
	}
	if _, e = ParseLRC(string(make([]byte, maxText+1)), 0); e == nil {
		t.Fatal("accepted oversized input")
	}
}
