package pdfDataExtractor

import (
	"strings"
)

var wDays = []string{ // Дни недели
	"понедельник",
	"вторник",
	"среда",
	"четверг",
	"пятница",
	"суббота",
	"воскресенье",
}

// getWDayFromString получает номер дня недели из строки даты "...понедельник..." -> 0.
func getWDayFromString(bigDate string) int {
	bigDate = strings.ToLower(bigDate)

	for idx, day := range wDays {
		if strings.Contains(bigDate, day) {
			return idx
		}
	}

	return -1
}

// getOptimalDateOffset получает нужное смещение дней что бы привести одну дату к другой.
// Выбирается минимальное смещение по + или - что бы дни недели сходились.
// Расчёт на не большие ошибки в растасовке дат составителями.
func getOptimalDateOffset(currentWDay, targetWDay int) int {
	const daysCount = 7 // Дней в неделе 7
	var (
		f = targetWDay - currentWDay
		s = daysCount - abs(f) // Ну типа как abs :)
	)

	// s всегда с другим знаком от
	if f >= 0 {
		s *= -1
	}

	if abs(f) < abs(s) {
		return f
	} else {
		return s
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
