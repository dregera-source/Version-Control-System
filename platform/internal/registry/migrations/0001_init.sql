-- Схема модуля registry (ADR-001, п. 5). Каждый модуль владеет только своей схемой;
-- соединений таблиц между схемами нет. Правило проверяет tools/archlint.
--
-- В каркасе миграция не применяется: хранение пока в памяти,
-- мигратор появится в срезе 1 этапа 1.

CREATE SCHEMA IF NOT EXISTS registry;

CREATE TABLE registry.projects (
    id          text        PRIMARY KEY,
    org         text        NOT NULL,
    slug        text        NOT NULL,
    name        text        NOT NULL,
    created_at  timestamptz NOT NULL,
    updated_at  timestamptz NOT NULL,
    UNIQUE (org, slug)
);
