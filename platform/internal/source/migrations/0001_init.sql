-- Схема модуля source (ADR-001, п. 5).
-- В каркасе миграция не применяется: хранение пока в памяти.

CREATE SCHEMA IF NOT EXISTS source;

CREATE TABLE source.bindings (
    id          text        PRIMARY KEY,
    -- Ссылается на проект модуля registry, но без внешнего ключа на registry.projects:
    -- соединений между схемами нет, целостность обеспечивает проверка через registry/api.
    project_id  text        NOT NULL,
    provider    text        NOT NULL,
    url         text        NOT NULL,
    created_at  timestamptz NOT NULL
);

CREATE INDEX bindings_project_idx ON source.bindings (project_id);
