package pdfDataExtractor

import (
	"fmt"
)

func resolveDates(fileData *FileData) {
	var weeks [][7][]*PageData

	{
		pi := []*PageData{}
		for i := range fileData.PagesInfo {
			pi = append(pi, &fileData.PagesInfo[i])
		}
		weeks = makeWeeks(pi)
	}

	for i := range weeks {
		weeks[i] = normalizeWeek(weeks[i])
		week := weeks[i]

		// Исправление даты под слот
		for newDayIdx := range week {
			if len(week[newDayIdx]) == 0 {
				continue
			}

			el := week[newDayIdx][0]
			oldDayIdx := (int(el.date.Weekday()) + 6) % 7

			if len(week[newDayIdx]) != 0 {
				if newDayIdx != oldDayIdx {
					Settings.Logger.Warn(fmt.Sprintf(
						"Перемещение дня недели с %d на %d",
						oldDayIdx, newDayIdx,
					))

					offset := getOptimalDateOffset(oldDayIdx, newDayIdx)
					el.date = el.date.AddDate(0, 0, offset)

					y, w := el.date.ISOWeek()
					el.DateWeekNumber = y*100 + w
					el.DateDayNumber = el.DateWeekNumber*10 + (int(el.date.Weekday())+6)%7
				}
			}
		}
	}
}

// makeWeeks создаёт недели со слотами из слайса элементов.
func makeWeeks(rawData []*PageData) [][7][]*PageData {
	var (
		weeks  = [][7][]*PageData{} // Чё то типа ячеек
		wNumbs = map[int]int{}      // Номера недель в индексы
	)

	for _, el := range rawData {
		var (
			_, wNum      = (*el).date.ISOWeek()                // Номер недели в году
			internalWDay = (int((*el).date.Weekday()) + 6) % 7 // Номер дня недели: 0-6
		)

		// Неделя встречается впервые
		if _, ok := wNumbs[wNum]; !ok {
			wNumbs[wNum] = len(wNumbs)
			weeks = append(weeks, [7][]*PageData{})
		}

		// Добавление элемента в нужную ему ячейку недель
		wIdx := wNumbs[wNum]
		weeks[wIdx][internalWDay] = append(weeks[wIdx][internalWDay], el)
	}

	return weeks
}

// normalizeWeek чинит неделю, что бы в каждом слоте было по 1 элементу.
func normalizeWeek(week [7][]*PageData) [7][]*PageData {
	var backEmpSize int // Свободное место до текущего слота

	for wIdx, window := range week {

		switch len(window) {
		case 0:
			backEmpSize += 1
		case 1:
			backEmpSize = 0
		}

		var forwardEmpSize = 6 - wIdx // Свободное место после текущего слота
		for len(window) > 1 {
			var (
				wLen    = len(window)
				newWIdx = 0 // В какой слот положим
				target  = 0 // Какой элемент переложим
			)

			// Выбор слота
			if backEmpSize > 0 {
				newWIdx = wIdx - backEmpSize
				backEmpSize--
			} else if forwardEmpSize > 0 {
				target = wLen - 1

				if forwardEmpSize < wLen-1 {
					panic("Не удалось расправить дни недели")
				}

				newWIdx = wIdx + wLen - 1
				forwardEmpSize--
			} else {
				panic("Не удалось расправить дни недели")
			}

			// Перемещение в выбранный слот
			week[newWIdx] = append(week[newWIdx], window[target])
			if target == 0 {
				window = window[1:]
			} else {
				window = window[:target]
			}

			// В выбранном слоте должно быть 1 элемент
			if len(week[newWIdx]) > 1 {
				panic("Не удалось расправить дни недели")
			}

			// После всей расстановки окна сзади больше нет
			if len(window) == 1 {
				backEmpSize = 0
			}

			week[wIdx] = window
		}
	}

	return week
}
