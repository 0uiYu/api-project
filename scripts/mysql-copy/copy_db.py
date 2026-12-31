"""Only run with the migration wrapper, against an isolated fresh MySQL volume."""
import datetime as dt
from decimal import Decimal
import hashlib
import json
import os
import re
import sys
import psycopg
from psycopg.types.json import set_json_loads
import pymysql


def ident(name):
    if not re.fullmatch(r'[a-zA-Z_][a-zA-Z_0-9]*', name):
        raise ValueError("Unsupported SQL identifier")
    return name


def convert(v):
    if isinstance(v, bool):
        return int(v)
    if isinstance(v, dt.datetime) and v.tzinfo:
        return v.astimezone(dt.timezone.utc).replace(tzinfo=None)
    return v


def digest(row, kinds):
    values = []
    for v, kind in zip(row, kinds, strict=True):
        if v is None:
            values.append(None)
        elif kind == 'json':
            values.append(json.loads(v, parse_float=Decimal))
        elif isinstance(v, (int, float, Decimal)):
            values.append(str(Decimal(str(v)).normalize()))
        elif isinstance(v, bytes):
            values.append(v.hex())
        else:
            values.append(str(v))
    raw = json.dumps(values, sort_keys=True, default=str).encode()
    return int.from_bytes(hashlib.sha256(raw).digest())


def target_row(row, cols, precision, adjusted):
    result = []
    for col, value in zip(cols, row, strict=True):
        value = convert(value)
        digits = precision.get(col)
        if isinstance(value, dt.datetime) and digits is not None and digits < 6:
            unit = 10 ** (6 - digits)
            remainder = value.microsecond % unit
            if remainder:
                adjusted.add(col)
                value = value.replace(microsecond=value.microsecond - remainder)
        result.append(value)
    return tuple(result)


def different_fields(expected, actual, cols, kinds):
    return [c for c, k, a, b in zip(cols, kinds, expected, actual, strict=True)
            if digest([a], [k]) != digest([b], [k])]


def transfer(pg, my):
    src, dst = pg.cursor(), my.cursor()
    marker = ident(os.environ['COPY_MARKER'])
    dst.execute(f'SELECT 1 FROM `{marker}`')
    dst.fetchall()
    dst.execute(f'DROP TABLE `{marker}`')
    src.execute("SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY")
    src.execute("SET TIME ZONE 'UTC'")
    src.execute("SELECT table_name FROM information_schema.tables "
                "WHERE table_schema='public' AND table_type='BASE TABLE' ORDER BY 1")
    tables = [ident(r[0]) for r in src]
    if not {'users', 'channels', 'logs', 'tokens'}.issubset(tables):
        raise RuntimeError("Wrong or incomplete source database")
    dst.execute("SET time_zone='+00:00', sql_mode='STRICT_ALL_TABLES,NO_AUTO_VALUE_ON_ZERO'")
    dst.execute("SELECT table_name, engine FROM information_schema.tables "
                "WHERE table_schema=DATABASE() AND table_type='BASE TABLE'")
    engines = dict(dst.fetchall())
    for t in tables:
        if t not in engines and re.fullmatch('logs_cost_backup_[0-9]+', t):
            dst.execute(f'CREATE TABLE `{t}` LIKE logs')
            engines[t] = engines.get('logs')
        if engines.get(t) != 'InnoDB':
            raise RuntimeError(f"Missing or incompatible target table: {t}")
    my.begin()
    dst.execute('SET FOREIGN_KEY_CHECKS=0')
    for t in tables:
        src.execute("SELECT column_name FROM information_schema.columns "
                    "WHERE table_schema='public' AND table_name=%s ORDER BY ordinal_position", (t,))
        cols = [ident(r[0]) for r in src]
        dst.execute("SELECT column_name,data_type,datetime_precision FROM information_schema.columns "
                    "WHERE table_schema=DATABASE() AND table_name=%s", (t,))
        metadata = dst.fetchall()
        types = {c: kind for c, kind, _ in metadata}
        precision = {c: digits for c, kind, digits in metadata if kind in ('datetime', 'timestamp')}
        adjusted = set()
        if set(cols) - types.keys():
            raise RuntimeError(f"{t}: missing columns {set(cols) - types.keys()}")
        kinds = [types[c] for c in cols]
        fields = ','.join(f'`{c}`' for c in cols)
        pgfields = ','.join(f'"{c}"' for c in cols)
        placeholders = ','.join(['%s'] * len(cols))
        # Only remove bootstrap rows created by the isolated schema initializer.
        dst.execute(f'DELETE FROM `{t}`')
        total = checksum = 0
        with pg.cursor(name='stream_rows') as cur:
            cur.execute(f'SELECT {pgfields} FROM public."{t}"')
            while batch := cur.fetchmany(250):
                rows = [target_row(row, cols, precision, adjusted) for row in batch]
                dst.executemany(f'INSERT INTO `{t}` ({fields}) VALUES ({placeholders})', rows)
                checksum += sum(digest(row, kinds) for row in rows)
                total += len(rows)
        with my.cursor(pymysql.cursors.SSCursor) as check:
            check.execute(f'SELECT {fields} FROM `{t}`')
            count = 0
            for row in check:
                checksum -= digest(row, kinds)
                count += 1
        if total != count or checksum:
            detail = f'{t}: verification failed (source={total}, target={count})'
            if 'id' in cols and total == count:
                with pg.cursor(name='diagnose_rows') as cur:
                    cur.execute(f'SELECT {pgfields} FROM public."{t}"')
                    for original in cur:
                        expected = target_row(original, cols, precision, adjusted)
                        dst.execute(f'SELECT {fields} FROM `{t}` WHERE `id`=%s',
                                    (expected[cols.index('id')],))
                        actual = dst.fetchone()
                        if actual is None:
                            raise RuntimeError(detail + ': missing id')
                        diff = different_fields(expected, actual, cols, kinds)
                        if diff:
                            raise RuntimeError(detail + ': columns=' + ','.join(diff))
            raise RuntimeError(detail)
        if adjusted:
            print(f'{t}: fractional seconds truncated to MySQL precision: {sorted(adjusted)}')
        print(f'{t}: {count} verified')
    dst.execute('SET FOREIGN_KEY_CHECKS=1')
    my.commit()
    print(f'Committed {len(tables)} tables')


if __name__ == '__main__':
    if sys.argv[1:] not in (['prepare'], ['fresh-target']):
        sys.exit('Use scripts/migrate-mysql.ps1')
    try:
        with psycopg.connect(host='postgres', user='root', dbname='new-api') as pg, \
                pymysql.connect(host='mysql', user='api', database='new-api',
                                password=os.environ['MYSQL_PASSWORD'], charset='utf8mb4') as my:
            set_json_loads(lambda data: bytes(data).decode(), pg)
            if sys.argv[1] == 'prepare':
                cur = my.cursor()
                cur.execute('SHOW TABLES')
                if cur.fetchall():
                    raise RuntimeError('Target database is not empty. Refusing migration.')
                marker = ident(os.environ['COPY_MARKER'])
                cur.execute(f'CREATE TABLE `{marker}` (id INT PRIMARY KEY)')
            else:
                transfer(pg, my)
    except Exception as exc:
        # Driver messages may contain private rows or credentials.
        print(str(exc) if isinstance(exc, RuntimeError) else type(exc).__name__, file=sys.stderr)
        sys.exit(1)
