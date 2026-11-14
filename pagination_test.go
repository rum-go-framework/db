package db

import "testing"

func TestNewPage(t *testing.T) {
	tests := []struct {
		offset, limit int
		want          Page
	}{
		{0, 10, Page{0, 10}},
		{-5, 10, Page{0, 10}},
		{20, 0, Page{20, DefaultLimit}},
		{0, -1, Page{0, DefaultLimit}},
		{0, MaxLimit, Page{0, MaxLimit}},
		{0, MaxLimit + 1, Page{0, DefaultLimit}},
	}
	for _, tt := range tests {
		if got := NewPage(tt.offset, tt.limit); got != tt.want {
			t.Errorf("NewPage(%d, %d) = %+v, want %+v", tt.offset, tt.limit, got, tt.want)
		}
	}
}

func TestPageInfo(t *testing.T) {
	first := PageInfo{Page{0, 10}, 25}
	last := PageInfo{Page{20, 10}, 25}
	exact := PageInfo{Page{10, 10}, 20}
	if !first.HasNext() || first.HasPrev() {
		t.Error("first page: want next, no prev")
	}
	if last.HasNext() || !last.HasPrev() {
		t.Error("last page: want prev, no next")
	}
	if exact.HasNext() {
		t.Error("page ending exactly at total has no next")
	}
}
