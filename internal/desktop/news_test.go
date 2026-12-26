package desktop

import (
	"encoding/json"
	"testing"

	"arknights-linux-launcher/internal/yostar"
)

func TestSortNewsRowsNewestFirst(t *testing.T) {
	rows := []yostar.NewsRow{
		{Title: "Old", PublishTime: json.RawMessage(`1797217080762`)},
		{Title: "Newest", PublishTime: json.RawMessage(`"2026-12-25"`)},
		{Title: "Middle", PublishTime: json.RawMessage(`1798084800554`)},
		{Title: "Undated", PublishTime: json.RawMessage(`null`)},
	}

	sorted := sortNewsRowsNewestFirst(rows)
	if len(sorted) != 4 {
		t.Fatalf("expected 4 rows, got %d", len(sorted))
	}
	want := []string{"Newest", "Middle", "Old", "Undated"}
	for i, w := range want {
		if sorted[i].Title != w {
			t.Errorf("sorted[%d].Title = %q, want %q", i, sorted[i].Title, w)
		}
	}
	// Original slice must remain unmutated.
	if rows[0].Title != "Old" {
		t.Errorf("original slice was mutated: rows[0].Title = %q", rows[0].Title)
	}
}

func TestBannersChanged(t *testing.T) {
	a := []yostar.BannerItem{
		{BannerImg: "https://example.com/1.png", JumpURL: "https://a"},
		{BannerImg: "https://example.com/2.png", JumpURL: "https://b"},
	}
	same := []yostar.BannerItem{
		{BannerImg: "https://example.com/1.png", JumpURL: "https://a"},
		{BannerImg: "https://example.com/2.png", JumpURL: "https://b"},
	}
	diffURL := []yostar.BannerItem{
		{BannerImg: "https://example.com/1-new.png", JumpURL: "https://a"},
		{BannerImg: "https://example.com/2.png", JumpURL: "https://b"},
	}
	diffLen := []yostar.BannerItem{
		{BannerImg: "https://example.com/1.png", JumpURL: "https://a"},
	}

	if bannersChanged(a, same) {
		t.Fatal("expected identical banner lists to return false")
	}
	if !bannersChanged(a, diffURL) {
		t.Fatal("expected changed banner URL to return true")
	}
	if !bannersChanged(a, diffLen) {
		t.Fatal("expected changed banner count to return true")
	}
}
