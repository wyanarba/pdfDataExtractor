package pdfDataExtractor

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path"
	"slices"
	"strconv"
	"sync"
	"time"

	_ "image/jpeg"
	_ "image/png"

	"github.com/ledongthuc/pdf"
	"github.com/wyanarba/pdfDataExtractor/fileutils"
)

const (
	// Количество ячеек, которые являются шапкой таблицы
	HeaderColumnsCount = 3 // Горизонтальные
	HeaderRowsCount    = 2 // Вертикальные
)

func ProcessPdf(pdfFilePath string, buildingIndex int) (*FileData, error) {
	Settings.Logger.Info("a,aaa")

	var fileData = FileData{
		PdfFileName:   pdfFilePath,
		buildingIndex: buildingIndex,
	}

	fileData.imageMakersPool = make(chan struct{}, 10)

	// Обработка файла
	err := processPdf(&fileData)
	if err != nil {
		return nil, err
	}

	// Запись _Data.json
	{
		data, err := json.MarshalIndent(fileData, "", "    ")
		if err != nil {
			return nil, err
		}

		file, err := os.OpenFile(
			path.Join(Settings.BasePdfPath, strconv.Itoa(buildingIndex)+"_Data.json"),
			os.O_CREATE|os.O_WRONLY|os.O_TRUNC,
			0777,
		)
		if err != nil {
			return nil, err
		}
		defer file.Close()

		_, err = file.Write(data)
		if err != nil {
			return nil, err
		}
	}

	return &fileData, nil
}

// makeBaseImageFromPdf из страницы pdf делает изображение
func makeBaseImageFromPdf(pdfFilePath, PathToBasicImg string, pageNumber, DPI int) {
	err := exec.Command("magick", "-density", strconv.Itoa(DPI), // Утилита и флаги
		pdfFilePath+fmt.Sprintf("[%d]", pageNumber), // Файл pdf и страница
		"-background", "white", "-flatten", "-quality", "100", // Флаги
		PathToBasicImg, // Путь для сохранения
	).Run()
	if err != nil {
		Settings.Logger.Error("Ошибка при создании изображения: ", err)
		return
	}
}

// processPdf полный процесс обработки pdf файла
func processPdf(fileData *FileData) error {

	// Получение количества страниц в файле
	{
		f, r, err := pdf.Open(path.Join(Settings.BasePdfPath, fileData.PdfFileName))
		if err != nil {
			return err
		}
		defer f.Close()

		fileData.PagesCount = r.NumPage()

		fileData.PagesInfo = make([]PageData, fileData.PagesCount)
	}

	// Получение хэша файла
	{
		var (
			data []byte
			err  error
		)
		if data, err = os.ReadFile(path.Join(Settings.BasePdfPath, fileData.PdfFileName)); err != nil {
			return errors.Join(errors.New("Не удалось прочитать файл, для получения хэша"), err)
		} else {
			hash := sha256.Sum256(data)
			fileData.PdfFileHash = fmt.Sprintf("%x", hash)
		}
	}

	start := time.Now()

	// Обработка каждой страницы
	var (
		pool = make(chan struct{}, Settings.MaxWorkers)
		wg   = sync.WaitGroup{}
	)
	for pageNumber := range fileData.PagesCount {
		wg.Add(1)
		go func() {
			pool <- struct{}{}

			Settings.Logger.Info("Запущен ", pageNumber+1)
			processPdfPage(fileData, pageNumber, Settings.BaseImagesPath)

			<-pool
			wg.Done()
		}()

	}
	wg.Wait()

	// Удаление невалидных страниц
	fileData.PagesInfo = slices.DeleteFunc(fileData.PagesInfo, func(p PageData) bool {
		return p.isBrokenPage
	})
	fileData.PagesCount = len(fileData.PagesInfo)

	// Sync дат (но внешне они будут как старые)
	{
		resolveDates(fileData)
	}

	// TEMP таймер
	Settings.Logger.Info("Обработано за", time.Since(start))

	return nil
}

func processPdfPage(fileData *FileData, pageNumber int, imagesBaseFolder string) {
	// Добавление страницы
	fileData.PagesInfo[pageNumber] = PageData{
		BuildingIndex: fileData.buildingIndex,
		PdfPageNumber: pageNumber,
		DPI:           302,

		doFindChanges:   true,
		ChangedGroups:   make(map[string]struct{}),
		ChangedTeachers: make(map[string]struct{}),

		GroupCells:      make(map[string]([][2]int)),
		TeacherCells:    make(map[string]([][2]int)),
		oldGroupCells:   make(map[string]([][2]int)),
		oldTeacherCells: make(map[string]([][2]int)),
	}

	var (
		// Максимальное число страниц файла, для корректного расчёта смещения
		maxPages = 10

		// Смещение в названиях папок и файлов, для работы нескольких корпусов
		// Пример: индекс страницы 0 и индекс корпуса 0 -> 0; индекс страницы 2 индекс корпуса 1 -> 11
		offset = fileData.buildingIndex * maxPages

		// Папка, куда будут сохранены специальные версии картинок (для групп, преподавателей, дебага)
		specialImagesFolder = path.Join(imagesBaseFolder, strconv.Itoa(pageNumber+offset))

		// Путь к основной картинке с расписанием
		PathToBasicImg = path.Join(imagesBaseFolder, fmt.Sprintf("%d.png", pageNumber+offset))

		pageInfo = &fileData.PagesInfo[pageNumber]
	)

	// Очистка specialImagesFolder от старого расписания
	{
		// Проверка на существование папки
		info, err := os.Stat(specialImagesFolder)
		if err == nil && info.IsDir() {

			// Удаление папки с её содержимым
			if err := os.RemoveAll(specialImagesFolder); err != nil {
				log.Fatalf("Очистка папки не удалась: %v", err)
			}
		}

		// Создание новой пустой папки.
		if err := os.MkdirAll(specialImagesFolder, 0755); err != nil {
			log.Fatalf("Ошибка при создании папки: %v", err)
		}
	}

	// Обработка изображения
	{
		// Уменьшать DPI, пока фото не подойдёт под требования телеграмма
		var (
			imgIsDone = false // Готово
			imgIsUp   = false // Разрешение повышено до порога
		)

		for !imgIsDone {
			//Pdf page -> .png
			makeBaseImageFromPdf(
				path.Join(Settings.BasePdfPath, fileData.PdfFileName),
				PathToBasicImg,
				pageNumber,
				pageInfo.DPI,
			)
			Settings.Logger.Info("Страница запечена, DPI:", pageInfo.DPI)

			// Чтение получившейся картинки
			pageInfo.tempData.img = fileutils.ReadImg(PathToBasicImg)

			// Обрезка фона базовой картинки
			CropImage(
				pageInfo,
				PathToBasicImg,
			)

			// Защита от isBrokenPage
			if pageInfo.isBrokenPage {
				return
			}

			pageInfo.tempData.imgCh = fileutils.ReadImg(PathToBasicImg)

			rect := pageInfo.tempData.img.Rect
			size := rect.Dx() + rect.Dy() // Размер

			// Хочу что бы изображения были от 8 000
			if !imgIsUp {
				imgIsUp = true
				if size < 8000 {
					pageInfo.DPI = int(float64(pageInfo.DPI)/(float64(size)/1000.0)*8.0) + 1
					continue
				}
			}

			// Требование от телеграмм api, что бы длинна + ширина до 10 000
			if size >= 10000 {
				pageInfo.DPI -= 50
			} else {
				imgIsDone = true
			}
		}

		// Извлекаем информацию о ячейках таблицы по фото
		GetCellsFromImage(
			pageInfo,
			path.Join(specialImagesFolder, "temp.png"),
		)

		// Извлекаем текст из страницы .pdf и распределяем его по ячейкам
		ExtractText(
			pageInfo,
			path.Join(Settings.BasePdfPath, fileData.PdfFileName),
			pageNumber,
			path.Join(specialImagesFolder, "temp.png"),
		)

		fmt.Println(pageInfo.PdfPageNumber, pageInfo.DateFontSize)
		// Подготавливаем картинки с подписями над маленькими версиями расписания
		pageInfo.tempData.init(
			pageInfo.BuildingIndex,
			pageInfo.Date,
			pageInfo.DPI,
			pageInfo.DateFontSize,
			pageInfo.Cells[0][0].Border[0],
		)

		// Отслеживание изменений
		trackPageChanges(pageInfo, fileData.PdfFileHash)
		drawAllChangeMarks(pageInfo, pageInfo.tempData.imgCh)

		// Создаём изображения для преподавателей
		CreateTeachersImages(
			pageInfo,
			specialImagesFolder,
			fileData.imageMakersPool,
		)

		// Создаём изображения для групп
		CreateGroupsImages(
			pageInfo,
			specialImagesFolder,
			fileData.imageMakersPool,
		)

		// Сохранение картинки с надписями об изменениях
		fileutils.SaveImg(pageInfo.tempData.imgCh, PathToBasicImg)

		// Определяем тип изменений страницы (ChangesData)
		{
			if pageInfo.ChangesInfo == "" {
				if (len(pageInfo.ChangedGroups) == 0) && (len(pageInfo.ChangedTeachers) == 0) {
					pageInfo.ChangesInfo = NonChanged
				} else {
					pageInfo.ChangesInfo = Changed
				}
			}
		}
	}
}
