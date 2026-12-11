package push

import (
	"strings"

	"github.com/ATE826/Famigo/backend/internal/siteappearance"
)

var newYearTitles = map[string]string{
	"ru": siteappearance.GreetingTitle,
	"en": "Happy New Year!",
	"de": "Frohes neues Jahr!",
	"es": "¡Feliz Año Nuevo!",
	"ja": "あけましておめでとうございます！",
	"zh": "新年快乐！",
}

var categoryTitles = map[string]map[string]string{
	"ru": {"chat": "Новое сообщение", "calendar": "Обновление календаря", "reminder": "Напоминание о событии", "budget": "Обновление бюджета", "fridge": "Уведомление холодильника", "family": "Уведомление семьи", "release": "Обновление Famigo", "push_test": "Проверка уведомлений"},
	"en": {"chat": "New message", "calendar": "Calendar update", "reminder": "Event reminder", "budget": "Budget update", "fridge": "Fridge alert", "family": "Family notification", "release": "Famigo update", "push_test": "Notification test"},
	"de": {"chat": "Neue Nachricht", "calendar": "Kalender aktualisiert", "reminder": "Terminerinnerung", "budget": "Budget aktualisiert", "fridge": "Kühlschrankhinweis", "family": "Familienmitteilung", "release": "Famigo-Update", "push_test": "Benachrichtigungstest"},
	"es": {"chat": "Nuevo mensaje", "calendar": "Actualización del calendario", "reminder": "Recordatorio de evento", "budget": "Actualización del presupuesto", "fridge": "Aviso del frigorífico", "family": "Notificación familiar", "release": "Actualización de Famigo", "push_test": "Prueba de notificaciones"},
	"ja": {"chat": "新着メッセージ", "calendar": "カレンダーの更新", "reminder": "予定のリマインダー", "budget": "予算の更新", "fridge": "冷蔵庫のお知らせ", "family": "家族のお知らせ", "release": "Famigoの更新", "push_test": "通知テスト"},
	"zh": {"chat": "新消息", "calendar": "日历更新", "reminder": "日程提醒", "budget": "预算更新", "fridge": "冰箱提醒", "family": "家庭通知", "release": "Famigo 更新", "push_test": "通知测试"},
}

// Category labels are the default when an optional message preview is absent.
func pushText(language, kind, notificationTitle string, noFamily bool) (string, string) {
	if kind == "calendar" && strings.HasPrefix(notificationTitle, "Напоминание: ") {
		kind = "reminder"
	}
	if kind == "family" && noFamily && notificationTitle == "Famigo" {
		kind = "release"
	}
	fallback, ok := notices[language]
	if !ok {
		language = "en"
		fallback = notices[language]
	}
	if kind == "family" && noFamily && notificationTitle == siteappearance.GreetingTitle {
		return newYearTitles[language], fallback[1]
	}
	if title := categoryTitles[language][kind]; title != "" {
		return title, fallback[1]
	}
	return fallback[0], fallback[1]
}

func attachmentTitle(language, kind string) string {
	labels := map[string]map[string]string{
		"ru": {"voice": "Голосовое сообщение", "round": "Видеосообщение", "attachment": "Вложение"},
		"en": {"voice": "Voice message", "round": "Video message", "attachment": "Attachment"},
		"de": {"voice": "Sprachnachricht", "round": "Videonachricht", "attachment": "Anhang"},
		"es": {"voice": "Mensaje de voz", "round": "Mensaje de vídeo", "attachment": "Archivo adjunto"},
		"ja": {"voice": "音声メッセージ", "round": "動画メッセージ", "attachment": "添付ファイル"},
		"zh": {"voice": "语音消息", "round": "视频消息", "attachment": "附件"},
	}
	if labels[language] == nil {
		language = "en"
	}
	return labels[language][kind]
}
