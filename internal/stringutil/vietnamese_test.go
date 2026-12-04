package stringutil

import "testing"

func TestFoldVietnamese(t *testing.T) {
	for in, want := range map[string]string{
		"Huỳnh Tính Thành": "huynh tinh thanh",
		"ĐOÀN DUY NHẤT":    "doan duy nhat",
		"bé nhà em bỏ ăn":  "be nha em bo an",
		"Hué":             "hue", // NFD (e + dấu sắc rời) chuẩn hoá trước
		"0909 123":         "0909 123",
	} {
		if got := FoldVietnamese(in); got != want {
			t.Errorf("FoldVietnamese(%q) = %q, want %q", in, got, want)
		}
	}
	if len([]rune(VietnameseFrom)) != len([]rune(VietnameseTo)) || len([]rune(VietnameseFrom)) != 67 {
		t.Fatalf("translate tables: %d / %d", len([]rune(VietnameseFrom)), len([]rune(VietnameseTo)))
	}
	if got := LikeContains(`50%_a\b`); got != `%50\%\_a\\b%` {
		t.Fatalf("LikeContains: %s", got)
	}
}
