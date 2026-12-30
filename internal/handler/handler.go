package handler

import (
	"context"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"go.uber.org/zap"

	"github.com/thecodest22/YP_url-shortener/internal/service"
)

// Максимальные размеры сжатого и распакованного тела. Поставим одинаковые.
const (
	maxCompressedBodyBytes   = 1024 * 1024
	maxDecompressedBodyBytes = 1024 * 1024
)

// Config конфиг хэндлера.
type Config struct {
	BaseURL string
}

// handler - структура для использования в корневом роутере.
// Здесь общие поля, нужные для методов-хэндлеров, объявленных на роутере.
type handler struct {
	logger  *zap.Logger
	svc     urlShortener
	pgDB    Pinger
	baseURL string
}

type urlShortener interface {
	// Shorten - сократить URL и вернуть его ID для последующего резолва.
	Shorten(ctx context.Context, original string) (service.ShortenResult, error)

	// Resolve - вернуть оригинальный URL по его ID.
	Resolve(ctx context.Context, id string) (url string, err error)

	// ShortenBatch сокращает пакет URL и возвращает результаты в порядке входных элементов.
	ShortenBatch(ctx context.Context, originals []string) ([]service.ShortenResult, error)
}

// Pinger проверяет доступность базы данных.
type Pinger interface {
	Ping(ctx context.Context) error
}

// NewRouter - создает новый корневой роутер с нужными хэндлерами.
func NewRouter(
	logger *zap.Logger,
	svc urlShortener,
	pgDB Pinger,
	cfg Config,
) (http.Handler, error) {
	if err := validateBaseURL(cfg.BaseURL); err != nil {
		return nil, fmt.Errorf("base URL: %w", err)
	}

	h := &handler{
		logger:  logger,
		svc:     svc,
		pgDB:    pgDB,
		baseURL: cfg.BaseURL,
	}

	mux := chi.NewRouter()
	mux.Use(middleware.RequestID) // Вешает ID запроса в контекст
	mux.Use(requestLogger(logger))
	mux.Use(recoverer(logger))
	mux.Use(compressResponse(logger))
	mux.Use(limitRequestBody(maxCompressedBodyBytes)) // Перед декомпрессом вешаем лимит размера
	mux.Use(decompressRequest(logger))
	mux.Use(limitRequestBody(maxDecompressedBodyBytes)) // После декомпресса тоже вешаем лимит размера
	mux.Use(middleware.GetHead)                         // Добавляет обработку HEAD-запросов
	mux.Get("/healthz", h.health)
	mux.Get("/ping", h.pingPG)
	// Через With применяем нужные миддлвари только к конкретным ручкам
	mux.With(requireContentType(logger, "text/plain")).Post("/", h.shorten)
	mux.With(requireContentType(logger, "application/json")).Post("/api/shorten", h.shortenJSON)
	mux.With(requireContentType(logger, "application/json")).Post("/api/shorten/batch", h.shortenBatch)
	mux.Get("/{id}", h.resolve)
	return mux, nil
}
