package push

import (
	"strings"
	"testing"
)

func TestPushTitlesDescribeCategoryWithoutExposingDetails(t *testing.T) {
	tests := []struct {
		kind, title, want string
		noFamily          bool
	}{
		{"chat", "private-message", "Новое сообщение", false},
		{"calendar", "private-event", "Обновление календаря", false},
		{"calendar", "Напоминание: private-event", "Напоминание о событии", false},
		{"family", "Famigo", "Обновление Famigo", true},
		{"push_test", "Famigo", "Проверка уведомлений", true},
	}
	for _, tt := range tests {
		title, body := pushText("ru", tt.kind, tt.title, tt.noFamily)
		if title != tt.want || body == "" || strings.Contains(title+body, "private-") {
			t.Errorf("pushText(%q, %q) = %q, %q", tt.kind, tt.title, title, body)
		}
	}
}
