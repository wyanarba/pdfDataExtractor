package pdfDataExtractor

import (
	"encoding/json"
	"image"
	"log"
	"os"
	"path"
	"strings"
)

func trackPageChanges(newPage *PageData, newHash string) {
	newPage.ChangesInfo = NewPage

	var (
		oldPage PageData
		oldHash string
	)

	// Получение старой версии страницы
	{
		// Нет функции для загрузки предыдущей версии страницы
		if Settings.LoadFileInfoFunc == nil {
			return
		}

		dInfo, err := Settings.LoadFileInfoFunc(newPage.DateDayNumber, newPage.BuildingIndex)

		// Страница не найдена
		if err != nil || dInfo.Day != newPage.DateDayNumber {
			return
		}

		// Чтение oldFileInfo
		var oldFileInfo = &FileData{}
		{
			// 1. Открываем файл для чтения
			file, err := os.Open(path.Join(Settings.BaseStoragePath, dInfo.Hash, "file.json"))
			if err != nil {
				log.Fatalf("Ошибка при открытии файла: %v", err)
			}
			defer file.Close() // Обязательно закрываем файл в конце

			// 2. Создаем дешифратор и декодируем прямо из файла в переменную
			decoder := json.NewDecoder(file)
			if err := decoder.Decode(oldFileInfo); err != nil {
				log.Fatalf("Ошибка при разборе JSON: %v", err)
			}
		}

		// Неверно прочитанный файл
		if oldFileInfo.PagesCount < dInfo.Page || oldFileInfo.PagesInfo[dInfo.Page].DateDayNumber != newPage.DateDayNumber {
			return
		}

		oldPage = oldFileInfo.PagesInfo[dInfo.Page]
		oldHash = oldFileInfo.PdfFileHash
	}

	newPage.ChangesInfo = ""

	// copyChangeStatus копирует информацию о изменении ячеек
	copyChangeStatus := func(newCell, oldCell *CellData) {
		if oldCell.IsChanged {
			newCell.IsChanged = true
		}
		if oldCell.IsChangedEarlier {
			newCell.IsChangedEarlier = true
		}
	}

	// compareCell сравнивает две ячейки по тексту
	compareCell := func(newCell, oldCell *CellData) {
		var (
			newLines []string
			oldLines []string
			newDfs   = map[string]int{} // Различия
			oldDfs   = map[string]int{}
		)

		// Получение линий
		newLines = strings.Split(newCell.AllText, "\n")
		oldLines = strings.Split(oldCell.AllText, "\n")

		// Изменена ячейка ранее
		if oldCell.IsChangedEarlier || oldCell.IsChanged {
			newCell.IsChangedEarlier = true
		}

		// Разное количество линий
		if len(oldLines) != len(newLines) {
			newCell.IsChanged = true
			return
		}

		// Подсчёт линий
		for idx := range newLines {
			newDfs[newLines[idx]]++
			oldDfs[oldLines[idx]]++
		}

		// Разное количество элементов в картах
		if len(oldDfs) != len(newDfs) {
			newCell.IsChanged = true
			return
		}

		// Сравнение карт
		for key, val := range newDfs {
			if oldDfs[key] != val {
				newCell.IsChanged = true
				return
			}
		}
	}

	// Если размерность таблиц не одинаковая
	if (oldPage.CountCols != newPage.CountCols) || (oldPage.CountRows != newPage.CountRows) {
		newPage.ChangesInfo = NewPageDimensionsTable
		newPage.doFindChanges = false
		return
	}

	newPage.OldPdfFileHash = oldHash

	// Тот же самый файл что и раньше
	if newHash == oldHash {
		newPage.doFindChanges = false

		for colIdx := range newPage.CountCols {
			for rowIdx := range newPage.CountRows {
				var (
					newCell = newPage.Cells[colIdx][rowIdx]
					oldCell = oldPage.Cells[colIdx][rowIdx]
				)

				switch newCell.CellType {
				// Разделённая на две
				case CellType_Divided:
					copyChangeStatus(newCell.DividedParts[0], oldCell.DividedParts[0])
					copyChangeStatus(newCell.DividedParts[1], oldCell.DividedParts[1])
					if newCell.DividedParts[0].IsChanged || newCell.DividedParts[1].IsChanged {
						newCell.IsChanged = true
					}

				// Часть от большой ячейки
				case CellType_PartOfMerged:
					copyChangeStatus(newCell, oldCell)
					if newCell.IsChanged {
						newCell.MergedCell.IsChanged = true
					}
					if newCell.IsChangedEarlier {
						newCell.MergedCell.IsChangedEarlier = true
					}

				// Обычная ячейка
				default:
					copyChangeStatus(newCell, oldCell)
				}
			}
		}

		newPage.ChangedGroups = oldPage.ChangedGroups
		newPage.ChangedTeachers = oldPage.ChangedTeachers
		newPage.OldPdfFileHash = oldPage.OldPdfFileHash
		newPage.ChangesInfo = oldPage.ChangesInfo
		newPage.IsChangeEarlier = oldPage.IsChangeEarlier

		return
	}

	// Сравнение страницы
	{
		// Сравнение таблиц
		var (
			colCount = newPage.CountCols
			rowCount = newPage.CountRows
		)

		for colIdx := range colCount {
			for rowIdx := range rowCount {
				var (
					newCell = newPage.Cells[colIdx][rowIdx]
					oldCell = oldPage.Cells[colIdx][rowIdx]
				)

				// Разные типы ячеек
				if newCell.CellType != oldCell.CellType {
					newCell.IsChanged = true
					if newCell.CellType == CellType_PartOfMerged {
						newCell.MergedCell.IsChanged = true
					}
					continue
				}

				switch newCell.CellType {
				// Разделённая на две
				case CellType_Divided:
					compareCell(newCell.DividedParts[0], oldCell.DividedParts[0])
					compareCell(newCell.DividedParts[1], oldCell.DividedParts[1])
					if newCell.DividedParts[0].IsChanged || newCell.DividedParts[1].IsChanged {
						newCell.IsChanged = true
					}

				// Часть от большой ячейки
				case CellType_PartOfMerged:
					compareCell(newCell, oldCell)
					if newCell.IsChanged {
						newCell.MergedCell.IsChanged = true
					}
					if newCell.IsChangedEarlier {
						newCell.MergedCell.IsChangedEarlier = true
					}

				// Обычная ячейка
				default:
					compareCell(newCell, oldCell)
				}
			}
		}

		newPage.oldGroupCells = oldPage.GroupCells
		newPage.oldTeacherCells = oldPage.TeacherCells
	}

	// Проверка на изменение времени
	for _, cell := range newPage.Cells[2] {
		if cell.IsChanged {
			newPage.ChangesInfo = TimeChanged
		}
	}

	// Проверка изменения текста вне таблицы
	compareCell(&newPage.OtherText, &oldPage.OtherText)
	if newPage.OtherText.IsChanged {
		newPage.ChangesInfo = TimeChanged
	}

	switch oldPage.ChangesInfo {
	case TimeChanged, Changed:
		newPage.IsChangeEarlier = true
	}
}

func drawAllChangeMarks(pageInfo *PageData, img *image.RGBA) {

	for i := range pageInfo.CountCols {
		for j := range pageInfo.CountRows {
			cell := pageInfo.Cells[i][j]

			switch cell.CellType {
			case CellType_PartOfMerged:
				continue
			case CellType_Divided:
				cell.DividedParts[0].drawChangedMark(pageInfo, img)
				cell.DividedParts[1].drawChangedMark(pageInfo, img)
			default:
				cell.drawChangedMark(pageInfo, img)
			}
		}
	}

	for _, cell := range pageInfo.mergedCell {
		cell.drawChangedMark(pageInfo, img)
	}
}
