"""Say when Nepal Rastra Bank lists a table newer than the ones in fetch_nrb.py's SOURCES.

It only notifies: no table is downloaded, and SOURCES and data/lender_metrics.csv are
never touched. Every link listed above a class's SOURCES URL counts as new, whatever it
is called, because NRB's titles and slugs carry typos. A page that fails to load or no
longer lists the SOURCES URL exits non-zero, so a broken check never reads as "nothing new".

.github/workflows/nrb-watch.yml runs it daily. GitHub pauses scheduled workflows in a
public repo after 60 days without activity; turn it back on from the Actions tab.

Usage: uv run --script scripts/check_nrb.py [--open-issues]   (the flag needs gh, and is for the workflow)
"""

# /// script
# requires-python = ">=3.11"
# dependencies = []
# ///

import argparse
import html
import http.client
import json
import os
import re
import subprocess
import sys
import time
import urllib.request

from fetch_nrb import SOURCES

SITE = "https://www.nrb.org.np"
# department -> (listing page, newest first, and the classes it lists)
PAGES = {
    "bsd": (f"{SITE}/category/key-financial-indicators/?department=bsd", ["commercial"]),
    "fisd": (f"{SITE}/category/key-financial-highlights/?department=fisd", ["development", "finance"]),
    "mfd": (f"{SITE}/category/key-financial-indicators/?department=mfd", ["microfinance"]),
}
# How the shared page's slugs and titles name each class.
SHARED = {"development": "development bank", "finance": "finance compan"}
LABEL = "ready-for-human"

Tables = dict[str, tuple[str, list[str]]]  # URL -> (title, classes it may belong to)


def get(url: str) -> str:
    request = urllib.request.Request(url, headers={"User-Agent": "Mozilla/5.0"})
    for wait in (10, 60, None):  # NRB has dropped every connection for half a minute
        try:
            with urllib.request.urlopen(request, timeout=30) as res:
                return res.read().decode(errors="replace")
        except (OSError, http.client.HTTPException):
            if wait is None:
                raise
            time.sleep(wait)


def links(page: str, department: str) -> dict[str, str]:
    """URL -> title of the department's posts, in page order; menu links live under /departments/."""
    out: dict[str, str] = {}
    for url, text in re.findall(r"""<a\s[^>]*?href=["']([^"'\s]+)["'][^>]*>(.*?)</a>""", page, re.DOTALL):
        if url.startswith(f"{SITE}/{department}/"):
            title = " ".join(html.unescape(re.sub(r"<[^>]+>", " ", text)).split())
            out[url] = out.get(url) or title
    return out


def of_another_class(sector: str, url: str, title: str) -> bool:
    name = f"{url} {title}".lower().replace("-", " ")
    named = [s for s, words in SHARED.items() if words in name]
    return bool(named) and sector not in named


def new_tables(page: str, department: str, current: dict[str, str]) -> tuple[Tables, list[str]]:
    """The tables listed above each class's current URL, and an error for each URL not listed."""
    listed = links(page, department)
    new: Tables = {}
    errors = []
    for sector, known in current.items():
        if known not in listed:
            errors.append(f"{sector}: {known} is not among the {len(listed)} tables listed")
            continue
        for url in list(listed)[: list(listed).index(known)]:
            if sector in SHARED and of_another_class(sector, url, listed[url]):
                continue
            new.setdefault(url, (listed[url], []))[1].append(sector)
    return new, errors


def gh(*args: str) -> str:
    return subprocess.run(["gh", *args], check=True, stdout=subprocess.PIPE, text=True).stdout


def open_issues(tables: Tables, gh=gh) -> None:
    # Every author's issues: gh's author filter answers an unmatched bot spelling with an empty list, not an error.
    issues = json.loads(gh("issue", "list", "--state", "all", "--limit", "1000", "--json", "body"))
    opened = {word for issue in issues for word in issue["body"].split()}
    labels = json.loads(gh("label", "list", "--limit", "1000", "--json", "name"))
    label = ["--label", LABEL] if {"name": LABEL} in labels else []
    for url, (title, sectors) in tables.items():
        if url in opened:
            print(f"already has an issue: {url}")
            continue
        classes = " or ".join(sectors)
        body = f"""Nepal Rastra Bank lists a table that is not in `SOURCES`.

Class: {classes}
Link: {url}

To add it (`docs/data.md`, "Lender metrics"):

1. Change the period and URL of that class in `SOURCES` in `scripts/fetch_nrb.py`.
2. Run `uv run --script scripts/fetch_nrb.py` from the repo root.
3. Review the diff of `data/lender_metrics.csv`.
4. Deploy the API.
"""
        owner = os.environ["GITHUB_REPOSITORY_OWNER"]
        name = f"New NRB table, {classes}: {title or url}"
        print(gh("issue", "create", "--title", name, "--body", body, "--assignee", owner, *label).strip())


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--open-issues", action="store_true", help="open a GitHub issue for each new table")
    args = parser.parse_args()

    tables: Tables = {}
    errors = []
    for department, (listing, sectors) in PAGES.items():
        try:
            page = get(listing)
        except (OSError, http.client.HTTPException) as e:
            errors.append(f"{', '.join(sectors)}: {listing} did not load, {e!r}")
            continue
        new, missing = new_tables(page, department, {s: SOURCES[s][2] for s in sectors})
        tables |= new
        errors += missing

    for url, (title, sectors) in tables.items():
        print(f"new, {' or '.join(sectors)}: {title} {url}")
    for error in errors:
        print(f"error, {error}", file=sys.stderr)
    if not tables and not errors:
        print("nothing new")
    if args.open_issues and tables:
        open_issues(tables)
    return 1 if errors else 0


if __name__ == "__main__":
    sys.exit(main())
