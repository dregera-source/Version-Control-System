# -*- coding: utf-8 -*-
"""Проверка идентификаторов и производная трассировка комплекта требований.

Запуск из папки комплекта:   python tools/trace.py            (только проверка)
                             python tools/trace.py --write    (проверка и обновление производных таблиц)

Что делает:
1. Собирает все определённые идентификаторы: первая ячейка строки таблицы или заголовок.
2. Находит все упоминания идентификаторов в комплекте и сообщает о ссылках на неопределённые.
3. Проверяет бэклог: каждая строка ссылается на существующие BR / NFR / GL / роли / функции и на гипотезу ценности.
4. С ключом --write заполняет производные части реестров:
   столбец Features в трассировке правил и NFR, таблицу трассировки глоссария.
Скрипт ничего не знает о содержании: только идентификаторы и таблицы.
"""
import io
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
WRITE = "--write" in sys.argv

ID_RE = re.compile(
    r"\b(?:GL-\d{3}|TI-\d{3}|HB-\d{3}|GC-\d{3}|NFR-\d{3}|DM-GAP-\d{3}|"
    r"BR-[A-Z]+-\d{3}|OQ-[A-Z]+-\d{3}|R-[A-Z]+-\d{2}|RES-\d{2}|ACT-\d{2}|"
    r"F-\d{1,2}\.\d{2}|FA-\d{1,2}|VH-\d{2}|EXP-\d{2}|ADR-\d{3}|DOM-\d{2}|LIM-\d{2}|RSK-\d{2}|IF-\d{2}|AD-\d{2})\b")
DEF_ROW = re.compile(r"^\|\s*\*{0,2}\[?(" + ID_RE.pattern[2:-2] + r")\]?(?:\([^)]*\))?\*{0,2}\s*(?:—[^|]*)?\|")
DEF_HEAD = re.compile(r"^#{1,6}\s+(?:.*?\s)?(" + ID_RE.pattern[2:-2] + r")\b")
RANGE_RE = re.compile(r"\b((?:BR-[A-Z]+-|NFR-|GL-|HB-|VH-|EXP-|ADR-)\d{2,3})\s*—\s*((?:BR-[A-Z]+-|NFR-|GL-|HB-|VH-|EXP-|ADR-)\d{2,3})\b")
RANGE_F = re.compile(r"\b(F-\d{1,2}\.)(\d{2})\s*[—…]\s*F-\d{1,2}\.(\d{2})\b")


def md_files():
    for base, dirs, files in os.walk(ROOT):
        dirs[:] = [d for d in dirs if d not in ("_sources", "tools", ".git")]
        for f in sorted(files):
            if f.endswith(".md"):
                yield os.path.join(base, f)


def read(path):
    return io.open(path, encoding="utf-8").read()


def rel(path):
    return os.path.relpath(path, ROOT).replace("\\", "/")


def expand_ranges(text):
    """BR-OBJ-001 — BR-OBJ-005 -> все идентификаторы диапазона."""
    out = []
    for a, b in RANGE_RE.findall(text):
        pa, na = a.rsplit("-", 1)
        pb, nb = b.rsplit("-", 1)
        if pa == pb and int(na) < int(nb):
            out += ["%s-%0*d" % (pa, len(na), i) for i in range(int(na), int(nb) + 1)]
    for pref, a, b in RANGE_F.findall(text):
        if int(a) < int(b):
            out += ["%s%02d" % (pref, i) for i in range(int(a), int(b) + 1)]
    return out


defined, refs = {}, {}
for path in md_files():
    in_code = False
    for n, line in enumerate(read(path).splitlines(), 1):
        if line.lstrip().startswith("```"):
            in_code = not in_code
        m = None if in_code else (DEF_ROW.match(line) or DEF_HEAD.match(line))
        if m:
            defined.setdefault(m.group(1), (rel(path), n))
        for i in ID_RE.findall(line) + expand_ranges(line):
            refs.setdefault(i, []).append((rel(path), n))

# FA определяются бэклогом (ячейка Feature Area)
backlog_path = os.path.join(ROOT, "registers", "5-functional-backlog.md")
backlog = []
if os.path.exists(backlog_path):
    lines = read(backlog_path).splitlines()
    header = None
    for line in lines:
        if line.startswith("| ID |"):
            header = [c.strip() for c in line.strip("|").split("|")]
        elif header and line.startswith("| F-"):
            cells = [c.strip() for c in line.strip().strip("|").split("|")]
            row = dict(zip(header, cells))
            backlog.append(row)
            fa = re.match(r"(FA-\d+)", row["Feature Area"])
            if fa:
                defined.setdefault(fa.group(1), ("registers/5-functional-backlog.md", 0))

errors, warnings = [], []
for i, where in sorted(refs.items()):
    if i not in defined:
        places = sorted(set(w[0] for w in where))
        errors.append("не определён %s — упомянут в: %s" % (i, ", ".join(places[:4]) + (" …" if len(places) > 4 else "")))

# --- проверка бэклога
by_br, by_nfr, by_gl = {}, {}, {}
for row in backlog:
    fid = row["ID"]
    for col, store in (("BR", by_br), ("NFR", by_nfr), ("GL", by_gl)):
        for i in ID_RE.findall(row[col]):
            store.setdefault(i, []).append(fid)
    if not ID_RE.findall(row.get("Value", "")):
        errors.append("%s: нет гипотезы ценности (BR-GEN-003)" % fid)
    if not ID_RE.findall(row["BR"]):
        warnings.append("%s: не названо ни одного правила" % fid)
    spec = re.search(r"\]\(([^)]+)\)", row.get("Spec", ""))
    if spec:
        sp = os.path.normpath(os.path.join(ROOT, "registers", spec.group(1)))
        if not os.path.exists(sp):
            warnings.append("%s: нет файла спецификации %s" % (fid, rel(sp)))
        elif fid not in read(sp):
            errors.append("%s: не описана в %s" % (fid, rel(sp)))

for kind, store in (("BR-", by_br), ("NFR-", by_nfr)):
    for i in sorted(d for d in defined if d.startswith(kind)):
        if i not in store:
            warnings.append("%s не назван ни одной функцией бэклога" % i)
for i in sorted(d for d in defined if d.startswith("HB-")):
    if len(set(w[0] for w in refs.get(i, []))) < 2:
        warnings.append("%s нигде не использован, кроме брифа" % i)


def fl(ids):
    return ", ".join(sorted(set(ids), key=lambda x: [int(n) for n in re.findall(r"\d+", x)])) if ids else "—"


def fill_features(path, prefix):
    """Заполняет столбец Features в таблице '## Traceability' реестра."""
    text = read(path)
    head, sep, tail = text.partition("## Traceability")
    out = []
    for line in tail.splitlines():
        m = re.match(r"^\|\s*(" + prefix + r"[A-Z0-9-]+)\s*\|", line)
        if m:
            cells = line.strip().strip("|").split("|")
            store = by_br if prefix == "BR-" else by_nfr
            cells[2] = " %s " % fl(store.get(m.group(1), []))
            line = "|" + "|".join(cells) + "|"
        out.append(line)
    io.open(path, "w", encoding="utf-8", newline="\n").write(head + sep + "\n".join(out) + "\n")


def fill_glossary(path):
    text = read(path)
    src = dict(re.findall(r"(GL-\d{3})=([^;\n]+)", (re.search(r"<!-- SRC(.*?)-->", text, re.S) or [None, ""])[1]))
    br_text = read(os.path.join(ROOT, "registers", "2-business-rules.md")).partition("## Traceability")[2]
    cites = {}
    for line in br_text.splitlines():
        m = re.match(r"^\|\s*(BR-[A-Z]+-\d{3})\s*\|([^|]*)\|", line)
        if m:
            for g in re.findall(r"GL-\d{3}", m.group(2)):
                cites.setdefault(g, []).append(m.group(1))
    rows = ["| ID | Rules / NFRs / Features | Source |", "|---|---|---|"]
    for g in sorted(d for d in defined if d.startswith("GL-")):
        both = cites.get(g, []) + by_gl.get(g, [])
        rows.append("| %s | %s | %s |" % (g, fl(both), src.get(g, "[DSN]").strip()))
        if not both:
            warnings.append("%s не назван ни правилом, ни функцией" % g)
    new = re.sub(r"(<!-- TRACE:BEGIN glossary -->).*?(<!-- TRACE:END glossary -->)",
                 lambda m: m.group(1) + "\n" + "\n".join(rows) + "\n" + m.group(2), text, flags=re.S)
    io.open(path, "w", encoding="utf-8", newline="\n").write(new)


if WRITE:
    fill_features(os.path.join(ROOT, "registers", "2-business-rules.md"), "BR-")
    fill_features(os.path.join(ROOT, "registers", "2.2-nfr.md"), "NFR-")
    fill_glossary(os.path.join(ROOT, "registers", "1-glossary.md"))

kinds = {}
for i in defined:
    k = re.match(r"[A-Z]+(?:-GAP)?", i).group(0)
    kinds[k] = kinds.get(k, 0) + 1
print("Определено идентификаторов: %d  (%s)" % (len(defined), ", ".join("%s %d" % kv for kv in sorted(kinds.items()))))
print("Функций в бэклоге: %d" % len(backlog))
for title, key in (("по выпускам", "Release"), ("по приоритетам", "Priority"), ("по стадиям", "Stage")):
    c = {}
    for r in backlog:
        c[r.get(key, "—")] = c.get(r.get(key, "—"), 0) + 1
    print("  %s: %s" % (title, ", ".join("%s — %d" % kv for kv in sorted(c.items()))))
print("Ошибок: %d, предупреждений: %d" % (len(errors), len(warnings)))
for e in errors:
    print("  ОШИБКА  " + e)
for w in warnings:
    print("  предупр. " + w)
sys.exit(1 if errors else 0)
