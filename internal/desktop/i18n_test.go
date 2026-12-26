package desktop

import (
	"reflect"
	"strings"
	"testing"
)

func TestAllSupportedLangPacksComplete(t *testing.T) {
	if len(SupportedLanguages) != 5 {
		t.Fatalf("expected 5 supported languages, got %d", len(SupportedLanguages))
	}

	for _, opt := range SupportedLanguages {
		lp := GetLangPack(opt.Code)
		if lp.Code != opt.Code {
			t.Errorf("GetLangPack(%q).Code = %q, want %q", opt.Code, lp.Code, opt.Code)
		}

		v := reflect.ValueOf(lp)
		typ := v.Type()
		for i := 0; i < v.NumField(); i++ {
			if v.Field(i).Kind() == reflect.String {
				val := strings.TrimSpace(v.Field(i).String())
				if val == "" {
					t.Errorf("LangPack[%q].%s is empty", opt.Code, typ.Field(i).Name)
				}
			}
		}

		msg := lp.FormatIncomplete(12)
		if !strings.Contains(msg, "12") {
			t.Errorf("LangPack[%q].FormatIncomplete(12) = %q, expected count 12", opt.Code, msg)
		}
	}
}

func TestGetLangPackFallbackAndNormalization(t *testing.T) {
	if got := GetLangPack("ID").Code; got != "id" {
		t.Errorf("GetLangPack(ID) = %q, want id", got)
	}
	if got := GetLangPack("jp").Code; got != "ja" {
		t.Errorf("GetLangPack(jp) = %q, want ja", got)
	}
	if got := GetLangPack("cn").Code; got != "zh" {
		t.Errorf("GetLangPack(cn) = %q, want zh", got)
	}
	if got := GetLangPack("kr").Code; got != "ko" {
		t.Errorf("GetLangPack(kr) = %q, want ko", got)
	}
	if got := GetLangPack("unknown-lang").Code; got != "en" {
		t.Errorf("GetLangPack(unknown-lang) = %q, want en", got)
	}
}
