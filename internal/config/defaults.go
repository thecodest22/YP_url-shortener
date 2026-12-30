package config

import (
	"time"
)

// Константы нужны, т.к. ими пользуемся и при получении структуры конфигов с дефолтами,
// и в тестах, чтобы обеспечить соответствие.
const (
	defaultLogLevel          = "INFO"
	defaultLogFormat         = "text"
	defaultServerAddr        = "localhost:8080"
	defaultBaseURL           = "http://localhost:8080"
	defaultFileStoragePath   = "urls.json"
	defaultDatabaseDSN       = "" // Оставляем пустым, т.к. DSN для БД должны задаваться явно - через env или CLI
	defaultReadHeaderTimeout = 5 * time.Second
	defaultShutdownTimeout   = 5 * time.Second
)

// defaultRawConfig создает начальную конфигурацию в виде rawConfig
// с дефолтами уровня кода.
func defaultRawConfig() rawConfig {
	return rawConfig{
		Server: rawServerConfig{
			Addr:              defaultServerAddr,
			ReadHeaderTimeout: defaultReadHeaderTimeout,
			ShutdownTimeout:   defaultShutdownTimeout,
		},
		Logger: rawLoggerConfig{
			Level:  defaultLogLevel,
			Format: defaultLogFormat,
		},
		Handler: rawHandlerConfig{
			BaseURL: defaultBaseURL,
		},
		FileStorage: rawFileStorageConfig{
			Path: defaultFileStoragePath,
		},
		Postgres: rawPostgresConfig{
			DSN: defaultDatabaseDSN,
		},
	}
}
