package main

import (
	"strings"
	"testing"
	"time"

	"tmr-bot/discord"
	"tmr-bot/sources"
)

func firstTextOf(msg discord.Message) string {
	if len(msg.Components) == 0 || len(msg.Components[0].Components) == 0 {
		return ""
	}
	return msg.Components[0].Components[0].Content
}

func TestBuildMessageResurfacedHeading(t *testing.T) {
	it := sources.Item{
		Source:      "moe",
		Kind:        sources.KindNewSeries,
		Title:       "Mối Quan Hệ Tựa Trò Chơi",
		Chapter:     "Chương 3",
		Resurfaced:  true,
		Description: "Đọc truyện tranh Mối Quan Hệ Tựa Trò Chơi",
		Published:   time.Now(),
	}

	txt := firstTextOf(buildMessage("123", it))
	if !strings.Contains(txt, "# Đã cập nhật") {
		t.Errorf("resurfaced card thiếu tiêu đề 'Đã cập nhật': %q", txt)
	}
	if strings.Contains(txt, "# Truyện mới đã cập bến rồi đây") {
		t.Errorf("resurfaced card vẫn gắn mác truyện mới: %q", txt)
	}
	if !strings.Contains(txt, "**🏷️ Tên:** "+it.Title) {
		t.Errorf("resurfaced card mất phần nội dung đẹp: %q", txt)
	}

	it.Resurfaced = false
	txt = firstTextOf(buildMessage("123", it))
	if !strings.Contains(txt, "# Truyện mới đã cập bến rồi đây") {
		t.Errorf("new series card thiếu tiêu đề mặc định: %q", txt)
	}
}
