package pdfDataExtractor

import (
	"os"

	"github.com/sirupsen/logrus"
	"github.com/wyanarba/pdfDataExtractor/models"
)

// LoadFileInfo получает информацию о нужной странице и файле из бд.
type LoadFileInfo func(dayId int, buildingIndex int) (dailyPage models.DailyPage, err error)

type SettingsS struct {
	// Базовые пути
	BaseImagesPath  string
	BasePdfPath     string
	BaseStoragePath string

	MaxWorkers int

	LoadFileInfoFunc LoadFileInfo

	Logger *logrus.Logger
}

var (
	s = SettingsS{}
)

func SetExtractorPreferences(se SettingsS) {
	s = se

	if s.Logger == nil {
		initLogger()
	}
}

func initLogger() {
	logger := logrus.New()

	logger.SetOutput(os.Stdout)
	logger.SetFormatter(&logrus.TextFormatter{
		TimestampFormat:  "2006-01-02 15:04:05",
		FullTimestamp:    true,
		DisableTimestamp: false,

		ForceColors: true,

		ForceQuote:       true,
		QuoteEmptyFields: true,
	})
	logger.SetLevel(logrus.DebugLevel)

	s.Logger = logger
}
