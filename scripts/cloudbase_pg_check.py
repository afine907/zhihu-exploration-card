#!/usr/bin/env python3
"""把 Go 源码里内嵌的 PostgreSQL schema 逐条执行到云上环境，验证方言、权限与建表是否通过。

用途：云托管尚未开通时，先把「数据库这一步会不会报错」验掉。

    python scripts/cloudbase_pg_check.py -e <envId>
    python scripts/cloudbase_pg_check.py -e <envId> --dry-run     # 只列语句不执行
    python scripts/cloudbase_pg_check.py -e <envId> --only users  # 只跑匹配的表

说明：
- 源文件默认 server/internal/store/postgres/repo.go 的 `const schema = ...` 原始字符串。
- ExecutePGSql 每次只能执行一条语句，所以按行尾分号切分后逐条提交。
- 部分 DDL 直连执行会返回 InternalError，自动用 DO $$ ... EXECUTE ... $$ 包装重试一次。
"""
import argparse
import os
import re
import subprocess
import sys

DEFAULT_SRC = os.path.join("server", "internal", "store", "postgres", "repo.go")


def extract_schema(path: str) -> str:
    with open(path, encoding="utf-8") as f:
        text = f.read()
    m = re.search(r"const schema = `(.*?)\n`\n", text, re.S)
    if not m:
        sys.exit(f"在 {path} 里没找到 const schema 原始字符串")
    return m.group(1)


def split_statements(schema: str):
    """按「行尾分号」切分，丢掉纯注释行。"""
    stmts, buf = [], []
    for raw in schema.splitlines():
        line = raw.rstrip()
        if not line or line.lstrip().startswith("--"):
            continue
        buf.append(line)
        if line.endswith(";"):
            stmt = "\n".join(buf).strip()
            buf = []
            if stmt and stmt != ";":
                stmts.append(stmt)
    if buf:
        stmts.append("\n".join(buf).strip())
    return stmts


def tcb_cmd(args):
    """Windows 上 tcb 是 .cmd shim，必须经 cmd /c 调用。"""
    if os.name == "nt":
        return ["cmd", "/c", "tcb"] + args
    return ["tcb"] + args


def run_sql(env_id: str, sql: str):
    # 必须压成单行：Windows 上经 cmd /c 传参时，换行会把语句截断，
    # 表现为 "syntax error at end of input (42601)"。
    flat = " ".join(sql.split())
    proc = subprocess.run(
        tcb_cmd(["db", "execute", "-e", env_id, "--sql", flat]),
        capture_output=True, text=True, encoding="utf-8", errors="replace",
    )
    out = (proc.stdout or "") + (proc.stderr or "")
    ok = proc.returncode == 0 and "×" not in out
    return ok, out


def wrap_ddl(sql: str) -> str:
    body = sql.rstrip().rstrip(";").replace("'", "''")
    return "DO LANGUAGE plpgsql $$ BEGIN EXECUTE '%s'; END $$;" % body


def short(sql: str) -> str:
    flat = " ".join(sql.split())
    return flat[:72] + ("…" if len(flat) > 72 else "")


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("-e", "--env-id", required=True)
    ap.add_argument("--src", default=DEFAULT_SRC)
    ap.add_argument("--only", default="", help="只执行名字里含该子串的语句")
    ap.add_argument("--dry-run", action="store_true")
    args = ap.parse_args()

    stmts = split_statements(extract_schema(args.src))
    if args.only:
        stmts = [s for s in stmts if args.only in s]

    print(f"共 {len(stmts)} 条语句，目标环境 {args.env_id}")
    passed = failed = 0
    errors = []

    for i, sql in enumerate(stmts, 1):
        label = short(sql)
        if args.dry_run:
            print(f"  [{i:02d}] {label}")
            continue
        ok, out = run_sql(args.env_id, sql)
        if not ok and re.search(r"InternalError|Internal error", out, re.I):
            ok2, out2 = run_sql(args.env_id, wrap_ddl(sql))
            if ok2:
                print(f"  \033[32m✓\033[0m [{i:02d}] {label}  (DO 包装成功)")
                passed += 1
                continue
            out = out2
        if ok:
            print(f"  \033[32m✓\033[0m [{i:02d}] {label}")
            passed += 1
        else:
            print(f"  \033[31m✗\033[0m [{i:02d}] {label}")
            err = [l for l in out.splitlines() if l.strip() and "CloudBase CLI" not in l][-3:]
            for l in err:
                print(f"       {l.strip()}")
            failed += 1
            errors.append((label, "\n".join(err)))

    print(f"\n通过 {passed} 条，失败 {failed} 条")
    if errors:
        print("\n失败明细：")
        for label, err in errors:
            print(f"- {label}\n  {err}")
    return 1 if failed else 0


if __name__ == "__main__":
    raise SystemExit(main())
