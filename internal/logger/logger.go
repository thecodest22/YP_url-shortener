package logger

import (
	"errors"
	"fmt"
	"strings"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

var (
	ErrUnsupportedLogLevel = errors.New("unsupported log level")
	ErrUnsupportedFormat   = errors.New("unsupported log format")
)

var (
	// zapLogLevels - мапа для сопоставления значения "level" конфига с константами пакета "zap".
	zapLogLevels = map[string]zapcore.Level{
		"debug": zapcore.DebugLevel,
		"info":  zapcore.InfoLevel,
		"warn":  zapcore.WarnLevel,
		"error": zapcore.ErrorLevel,
	}
)

// Config конфигурация для логгера.
type Config struct {
	Level  string
	Format string
}

// newZapLogger возвращает указатель на настроенный логгер либы "zap".
func newZapLogger(lvl zapcore.Level, encoding string) (*zap.Logger, error) {
	// Это пресет настроек. Объявляем его, а потом переопределим нужные настройки.
	zapCfg := zap.NewProductionConfig()

	zapCfg.Level = zap.NewAtomicLevelAt(lvl)     // Минимальный уровень логирования. Можно менять во время работы.
	zapCfg.Encoding = encoding                   // Кодировщик: текстовый ("console") либо json.
	zapCfg.OutputPaths = []string{"stdout"}      // Куда выводить сами сообщения (по дефолту выводит в stderr).
	zapCfg.ErrorOutputPaths = []string{"stderr"} // Куда выводить внутренние ошибки логгера.

	zapCfg.Sampling = nil           // Отключает пропуск части повторяющихся записей: для миддлваря они нам все нужны.
	zapCfg.DisableStacktrace = true // Отключает автоматическое добавление стека вызовов к сообщениям высоких уровней.

	// Имена полей в json-формате.
	zapCfg.EncoderConfig.TimeKey = "datetime"
	zapCfg.EncoderConfig.LevelKey = "level"
	zapCfg.EncoderConfig.MessageKey = "msg"
	zapCfg.EncoderConfig.NameKey = "logger"
	zapCfg.EncoderConfig.CallerKey = "caller"

	// Представление значений полей. Передаются функции.
	zapCfg.EncoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder
	zapCfg.EncoderConfig.EncodeLevel = zapcore.CapitalLevelEncoder // Вывод в верхнем регистре (по дефолту в нижнем).
	zapCfg.EncoderConfig.EncodeDuration = zapcore.StringDurationEncoder
	zapCfg.EncoderConfig.EncodeCaller = zapcore.ShortCallerEncoder

	// Сам указатель на логгер и ошибка.
	return zapCfg.Build()
}

// New валидирует значения конфигурации и возвращает указатель на zap-логгер, настроенный в соответствии с ними.
func New(cfg Config) (*zap.Logger, error) {
	lvl, ok := zapLogLevels[strings.ToLower(cfg.Level)]
	if !ok {
		return nil, fmt.Errorf(
			"log level %q: %w",
			cfg.Level,
			ErrUnsupportedLogLevel,
		)
	}

	var encoding string

	switch strings.ToLower(cfg.Format) {
	case "text":
		encoding = "console"
	case "json":
		encoding = "json"
	default:
		return nil, fmt.Errorf(
			"log format %q: %w",
			cfg.Format,
			ErrUnsupportedFormat,
		)
	}

	log, err := newZapLogger(lvl, encoding)
	if err != nil {
		return nil, fmt.Errorf("build logger: %w", err)
	}

	return log, nil
}
