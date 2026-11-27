package scriptmodel

import (
	"reflect"
	"testing"
)

func TestShoutedWords(t *testing.T) {
	got := ShoutedWords("TRĨ… [pause 300ms] căn bệnh của nhà Tiền Lê… mà phải NẰM… thời Lê XIV [CẦN KIỂM TRA: NĂM]")
	want := []string{"TRĨ", "NẰM"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if w := ShoutedWords("Lý Công Uẩn dời đô. A B"); len(w) != 0 {
		t.Fatalf("no shouted words expected, got %v", w)
	}
}

func TestSoftenCaps(t *testing.T) {
	cases := map[string]string{
		"TRĨ… [pause 300ms] căn bệnh mà phải NẰM… mỗi lần.": "Trĩ… [pause 300ms] căn bệnh mà phải nằm… mỗi lần.",
		"Ông ấy. ĐÃ chết! VÌ sao?":                          "Ông ấy. Đã chết! Vì sao?",
		"vua Lê XIV [CẦN KIỂM TRA: NĂM SINH] rồi":           "vua Lê XIV [CẦN KIỂM TRA: NĂM SINH] rồi",
		"không có gì": "không có gì",
	}
	for in, want := range cases {
		if got := SoftenCaps(in); got != want {
			t.Errorf("SoftenCaps(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestScriptWarningsFlagShoutedWords(t *testing.T) {
	s, err := Parse([]byte(`{"title":"t","slides":[{"id":"a","title":"x","narration":"TRĨ… căn bệnh"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, w := range ScriptWarnings(s) {
		if w.SlideID == "a" && w.Fix == FixSoftenCaps {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected an all-caps warning with a fix, got %+v", ScriptWarnings(s))
	}
}

func TestWithSoftenedNarration(t *testing.T) {
	s, err := Parse([]byte(`{"title":"t","slides":[{"id":"a","title":"TRĨ","narration":"TRĨ… bệnh"},{"id":"b","narration":"ổn"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	out, changed, err := s.WithSoftenedNarration("")
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	got, err := Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if got.Slides[0].Narration != "Trĩ… bệnh" || got.Slides[0].Title != "TRĨ" {
		t.Fatalf("narration %q title %q", got.Slides[0].Narration, got.Slides[0].Title)
	}
	if _, changed, _ := got.WithSoftenedNarration("b"); changed {
		t.Fatal("slide b has nothing to soften")
	}
	if _, _, err := got.WithSoftenedNarration("zzz"); err == nil {
		t.Fatal("unknown slide must fail")
	}
}
