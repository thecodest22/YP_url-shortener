-- +goose Up
CREATE UNIQUE INDEX urls_original_url_key ON public.urls (original_url);

-- +goose Down
DROP INDEX public.urls_original_url_key;
