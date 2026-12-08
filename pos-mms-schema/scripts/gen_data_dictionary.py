#!/usr/bin/env python3
"""Generate docs/DATA_DICTIONARY.md from app.v_data_dictionary (needs psql on PATH).
Usage: PGHOST=.. PGPORT=.. python scripts/gen_data_dictionary.py [dbname] [user]"""
import csv, io, os, subprocess, sys

db = sys.argv[1] if len(sys.argv) > 1 else "posmms"
user = sys.argv[2] if len(sys.argv) > 2 else "app_owner"
sql = ("COPY (SELECT table_schema, table_name, COALESCE(table_comment,''), column_name, data_type, nullable, "
       "COALESCE(column_default,''), COALESCE(column_comment,'') FROM app.v_data_dictionary "
       "ORDER BY table_schema, table_name, ordinal_position) TO STDOUT WITH CSV")
out = subprocess.run(["psql", "-U", user, "-d", db, "-Atc", sql], capture_output=True, text=True, check=True).stdout
rows = list(csv.reader(io.StringIO(out)))
lines = ["# Data dictionary", "", "Generated from `app.v_data_dictionary` (COMMENT ON + information_schema).", ""]
current = None
for schema, table, tcomment, col, typ, nullable, default, ccomment in rows:
    if (schema, table) != current:
        current = (schema, table)
        lines += ["", f"## {schema}.{table}", ""]
        if tcomment:
            lines += [tcomment, ""]
        lines += ["| column | type | null | default | comment |", "|---|---|---|---|---|"]
    lines.append(f"| {col} | {typ} | {'yes' if nullable == 't' else ''} | {default.replace('|', '/')} | {ccomment} |")
path = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "docs", "DATA_DICTIONARY.md")
open(path, "w", encoding="utf-8").write("\n".join(lines) + "\n")
print(f"wrote {len(rows)} columns to {os.path.normpath(path)}")
