package config

import (
	"time"

	"github.com/thecodest22/YP_url-shortener/internal/handler"
	"github.com/thecodest22/YP_url-shortener/internal/httpserver"
	"github.com/thecodest22/YP_url-shortener/internal/logger"
	"github.com/thecodest22/YP_url-shortener/internal/storage/file"
	"github.com/thecodest22/YP_url-shortener/internal/storage/postgres"
)

type rawServerConfig struct {
	Addr              string        `yaml:"address" env:"SERVER_ADDRESS"`
	ReadHeaderTimeout time.Duration `yaml:"-"` // Не читаем из ямлика
	ShutdownTimeout   time.Duration `yaml:"-"`
}

type rawLoggerConfig struct {
	Level  string `yaml:"level" env:"LOG_LEVEL"`
	Format string `yaml:"format" env:"LOG_FORMAT"`
}

type rawHandlerConfig struct {
	BaseURL string `yaml:"base_url" env:"BASE_URL"`
}

type rawFileStorageConfig struct {
	Path string `yaml:"path" env:"FILE_STORAGE_PATH"`
}

type rawPostgresConfig struct {
	DSN string `yaml:"-" env:"DATABASE_DSN"`
}

// rawConfig - структура конфигов до окончательного преобразования.
// Сначала инициализиурем ее дефолтами проги, а потом применим значения
// из разных стадий сбора конфигов - файл, флаги, окружение.
// Здесь можем объявлять типы как базовые (string, int и т.д.), чтобы сначала выбрать значение
// из источника согласно приоритетам, а в конце провалидировать и привести к типу.
type rawConfig struct {
	Server      rawServerConfig      `yaml:"server"`
	Logger      rawLoggerConfig      `yaml:"logger"`
	Handler     rawHandlerConfig     `yaml:"handler"`
	FileStorage rawFileStorageConfig `yaml:"file_storage"`
	Postgres    rawPostgresConfig    `yaml:"postgres"`
}

// toConfig возвращает Config со значениями rawConfig
// после всех этапов применения значений конфигов из разных источников.
func (raw rawConfig) toConfig() Config {
	return Config{
		Server: httpserver.Config{
			Addr:              raw.Server.Addr,
			ReadHeaderTimeout: raw.Server.ReadHeaderTimeout,
			ShutdownTimeout:   raw.Server.ShutdownTimeout,
		},
		Logger: logger.Config{
			Level:  raw.Logger.Level,
			Format: raw.Logger.Format,
		},
		Handler: handler.Config{
			BaseURL: raw.Handler.BaseURL,
		},
		FileStorage: file.Config{
			Path: raw.FileStorage.Path,
		},
		Postgres: postgres.PostgresConfig{
			DSN: raw.Postgres.DSN,
		},
	}
}
