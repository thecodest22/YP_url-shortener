// Переиспользуемые сущности для тестов данного пакета.
package service

import (
	"context"
	"github.com/thecodest22/YP_url-shortener/internal/storage"
)

// Структуры для описания работы методов хранилища сервиса:
// фиксация принятых аргументов и количества вызовов, настройка возвращаемых данных, и т.д.
// ---------------------
type writeCallArgs struct {
	shortID     string
	originalURL string
}
type readCallArgs struct {
	shortID string
}

type mockURLStorage struct {
	// Сюда будем при инициализации явно добавлять ошибки или nil, соответствующие по порядку вызовам.
	writeRetErrs []error
	readRetURL   string
	readRetErr   error
	// Сюда будут записываться аргументы функции на каждый "вызов".
	writeCalledArgs []writeCallArgs
	readCalledArgs  []readCallArgs
}

// Объявляем методы на моке хранилища, чтобы оно имплементировало ожидаемый интерфейс,
// возвращало какие-то преднастроенные данные, но реально не делало запросы в хранилище.
// ---------------------
func (s *mockURLStorage) Write(_ context.Context, shortID, originalURL string) (storage.WriteResult, error) {
	callIndex := len(s.writeCalledArgs)
	s.writeCalledArgs = append(s.writeCalledArgs, writeCallArgs{
		shortID:     shortID,
		originalURL: originalURL,
	})

	if callIndex < len(s.writeRetErrs) && s.writeRetErrs[callIndex] != nil {
		return storage.WriteResult{}, s.writeRetErrs[callIndex]
	}
	return storage.WriteResult{ShortID: shortID, Created: true}, nil
}

func (s *mockURLStorage) Read(_ context.Context, shortID string) (string, error) {
	s.readCalledArgs = append(s.readCalledArgs, readCallArgs{
		shortID: shortID,
	})
	return s.readRetURL, s.readRetErr
}
