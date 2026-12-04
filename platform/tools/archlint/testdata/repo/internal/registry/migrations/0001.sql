CREATE SCHEMA IF NOT EXISTS registry;
CREATE TABLE registry.ok (id text PRIMARY KEY);
CREATE TABLE plain (id text);
create table if not exists source.foreign_table (id text);
CREATE TABLE registry.child (
    parent text REFERENCES source.parents (id),
    other  text REFERENCES ok (id),
    own    text REFERENCES registry.ok (id)
);
CREATE UNIQUE INDEX ok_idx ON registry.ok (id);
CREATE INDEX ON source.parents (id);
CREATE SCHEMA source;
-- CREATE TABLE source.in_comment (id text);
/* CREATE TABLE source.in_block_comment
   (id text); */
CREATE VIEW "Registry".v AS SELECT 1;
