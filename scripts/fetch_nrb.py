"""Read each listed lender's NPL and capital ratio (CAR) from Nepal Rastra Bank's
institution-wise "Key Financial Indicators" tables into data/lender_metrics.csv.

A table is read whole or refused whole (ADR 0002): a lender missing or repeated, a
name not listed below, another period in the heading, an unreadable value, or a
figure that fails the table's own arithmetic writes nothing for that table and
exits non-zero. Rows already in the CSV for other quarters are kept.

To add a quarter, change that sector's entry in SOURCES to the new period and URL.

Usage: uv run --script scripts/fetch_nrb.py   (needs pdftotext and pdfinfo, from poppler)
"""

# /// script
# requires-python = ">=3.11"
# dependencies = []
# ///

import csv
import pathlib
import re
import subprocess
import sys
import tempfile
import urllib.request
from typing import NamedTuple

OUT = pathlib.Path(__file__).resolve().parent.parent / "data" / "lender_metrics.csv"
FIELDS = ["symbol", "fiscal_year", "quarter", "npl_percent", "car_percent", "published_date", "source_url"]

# sector -> (fiscal year, quarter, URL). Each URL serves the PDF itself.
SOURCES = {
    "commercial": ("2083/84", "Q1", "https://www.nrb.org.np/bsd/2083-84-mid-october-2026/"),
    "development": (
        "2082/83",
        "Q4",
        "https://www.nrb.org.np/fisd/asar-end-2083-mid-july-2026-summary-development-banks/",
    ),
    "finance": (
        "2082/83",
        "Q4",
        "https://www.nrb.org.np/fisd/asar-end-2083-mid-july-2026-summary-finance-companies/",
    ),
    "microfinance": (
        "2082/83",
        "Q4",
        "https://www.nrb.org.np/mfd/key-financial-indicators-of-microfinance-institutions-as-on-asar-end-2083/",
    ),
}


class Layout(NamedTuple):
    """Positions of the columns read, counted from the first figure after the name."""

    columns: int
    core: int
    fund: int
    ccar: int
    car: int
    loan: int
    npl: int
    total: str  # label of the row that prints the loan-weighted NPL of the whole table


LAYOUTS = {
    "commercial": Layout(23, 0, 1, 2, 3, 6, 13, "Grand Total"),
    "development": Layout(16, 1, 2, 4, 5, 7, 13, "Total"),
    "finance": Layout(16, 1, 2, 4, 5, 7, 13, "Total"),
    "microfinance": Layout(19, 0, 1, 2, 3, 7, 13, "Weighted Average of MFIs"),
}

# NRB's name -> NEPSE symbol; None is an institution that is not listed. Matched by
# hand on 2026-12-23. Case and spacing are ignored.
NAMES: dict[str, dict[str, str | None]] = {
    "commercial": {
        "Nepal Bank Limited": "NBL",
        "Rastriya Banijya Bank": None,
        "Agriculture Development Bank": "ADBL",
        "Nabil Bank Limited": "NABIL",
        "Nepal Investment Mega Bank Limited": "NIMB",
        "Standard Chartered Bank Nepal Limited": "SCB",
        "Himalayan Bank Limited": "HBL",
        "Nepal SBI Bank Limited": "SBI",
        "Everest Bank Limited": "EBL",
        "NIC ASIA Bank Limited": "NICA",
        "Machhapuchhre Bank Limited": "MBL",
        "Kumari Bank Limited": "KBL",
        "Laxmi Sunrise Bank Limited": "LSL",
        "Siddhartha Bank Limited": "SBL",
        "Global IME Bank Limited": "GBIME",
        "Citizens Bank International Limited": "CZBIL",
        "Prime Commercial Bank Limited": "PCBL",
        "NMB Bank Limited": "NMB",
        "Prabhu Bank Limited": "PRVU",
        "Sanima Bank Limited": "SANIMA",
    },
    "development": {
        "Muktinath Bikas Bank Limited": "MNBBL",
        "Jyoti Bikas Bank Limited": "JBBL",
        "Garima Bikas Bank Limited": "GBBL",
        "Mahalaxmi Bikas Bank Limited": "MLBL",
        "Shine Resunga Development Bank Limited": "SHINE",
        "Lumbini Bikas Bank Limited": "LBBL",
        "Shangrila Development Bank Limited": "SADBL",
        "Kamana Sewa Bikas Bank Limited": "KSBBL",
        "Saptakoshi Development Bank Limited": "SAPDBL",
        "Excel Development Bank Limited": "EDBL",
        "Miteri Development Bank Limited": "MDB",
        "Sindhu Bikas Bank Limited": "SINDU",
        "Green Development Bank Limited": "GRDBL",
        "Corporate Development Bank Limited": "CORBL",
        "Narayani Development Bank Limited": "NABBC",
        "Salpa Bikas Bank Limited": "SABBL",
    },
    "finance": {
        "Nepal Finance Limited": "NFS",
        "Gorkhas Finance Limited": "GUFL",
        "Goodwill Finance Limited": "GFCL",
        "Shree Investment & Finance Co. Limited": "SIFC",
        "Best Finance Company Limited": "BFC",
        "Progressive Finance Limited": "PROFL",
        "Janaki Finance Company Limited": "JFL",
        "Pokhara Finance Limited": "PFL",
        "Central Finance Limited": "CFCL",
        "Multipurpose Finance Limited": "MPFL",
        "Guheshwori Merchant Banking & Finance Limited": "GMFIL",
        "ICFC Finance Limited": "ICFC",
        "Manjushree Finance Limited": "MFIL",
        "Reliance Finance Limited": "RLFL",
    },
    "microfinance": {
        "Sanakisan LBSL": "SKBBL",
        "First Microfinance LBSL": "FMDBL",
        "RSDC LBSL": "RSDC",
        "Nirdhan Uththan LBSL": "NUBL",
        "DEPROSC LBSL": "DDBL",
        "Chhimek LBSL": "CBBL",
        "Swabhalamban LBSL": "SWBBL",
        "Nerude Mirmire LBSL": "NMLBBL",
        "Mithila LBSL": "MLBBL",
        "Sworojgar LBSL": "SLBBL",
        "Kalika LBSL": "KMCDB",
        "Jana Uththan LBSL": "JSLBB",
        "Suryodaya Womi LBSL": "SWMF",
        "Laxmi LBSL": "LLBS",
        "Himalayan LBSL": "HLBSL",
        "Vijay LBSL": "VLBS",
        "NMB LBSL": "NMBMF",
        "Forward LBSL": "FOWAD",
        "Global IME LBSL": "GILB",
        "Mahuli LBSL": "MSLB",
        "Mero LBSL": "MERO",
        "Samata Gharelu LBSL": "SMATA",
        "Samudayik LBSL": "SLBSL",
        "National Microfinance LBSL": "NMFBS",
        "Gramin Bikas LBSL": "GBLBS",
        "Wean Nepal LBSL": None,
        "Unnati Sahakarya LBSL": "USLB",
        "NADEP LBSL": "NADEP",
        "Support LBSL": "SMB",
        "Aarambha Chautari LBSL": "ACLBSL",
        "Asha LBSL": "ALBSL",
        "Gurans LBSL": "GLBSL",
        "Ganapati LBSL": "GMFBS",
        "Infinity LBSL": "ILBS",
        "Swabhiman LBSL": "SMFBS",
        "Sampada LBSL": "SMPDA",
        "NIC Asia LBSL": "NICLBSL",
        "Mahila LBSL": "MLBSL",
        "Manushi LBSL": "MLBS",
        "Unique Nepal LBSL": "UNLB",
        "Upakar LBSL": "ULBSL",
        "Dhaulagiri LBSL": "DLBS",
        "CYC Nepal LBSL": "CYCL",
        "Nesdo Samriddha LBSL": "NESDO",
        "Swastik LBSL": "SWASTIK",
        "Shrijanshil LBSL": "SHLB",
        "Matribhumi LBSL": "MATRI",
        "Jeevan Bikas LBSL": "JBLB",
        "Aatmanirbhar LBSL": "ANLB",
        "Sanjeevani LBSL": None,
        "Aviyan LBSL": "AVYAN",
    },
}

# The month each quarter ends in, as NRB spells it.
MONTHS = {
    "Q1": "Ashwin|Ashoj|Asoj",
    "Q2": "Poush|Paush",
    "Q3": "Chaitra|Chait",
    "Q4": "Asar|Ashar|Asadh|Ashadh",
}

ROW = re.compile(r"\s*\d+\s+[A-Za-z]")
CELLS = re.compile(r"\s*(?:\d+\s+)?([A-Za-z][^\d]*?)((?:\s+(?:-|\(?-?[\d,]+(?:\.\d+)?\)?%?))+)\s*")


class Refused(Exception):
    """The table cannot be trusted, so none of it is written."""


def key(name: str) -> str:
    return " ".join(name.lower().split())


def number(cell: str) -> float:
    """'(252,716)' is negative in the accounts' style; '-' is an empty cell and never a figure."""
    if cell == "-":
        raise Refused("a figure that is read or checked is blank")
    value = float(re.sub(r"[(),%]", "", cell))
    return -value if cell.startswith("(") else value


def cells(line: str, layout: Layout) -> tuple[str, list[str]]:
    m = CELLS.fullmatch(line)
    if not m:
        raise Refused(f"unreadable row: {' '.join(line.split())[:80]}")
    figures = m[2].split()
    if len(figures) != layout.columns:
        raise Refused(f"{m[1].strip()}: {len(figures)} figures, expected {layout.columns}")
    return m[1].strip(), figures


def check_header(header: list[str], first_row: str, layout: Layout) -> None:
    """The NPL and CAR headings must stand over the columns read, so a moved column is refused."""
    spans = [m.span() for m in re.finditer(r"\S+", first_row)][-layout.columns :]
    # The microfinance table spells its capital ratio over three lines; the CAR arithmetic covers it.
    for label, column, required in (("NPL", layout.npl, True), ("CAR", layout.car, False)):
        found = [m for line in header for m in re.finditer(rf"(?<!Net )\b{label}\b", line)]
        if not found and required:
            raise Refused(f"no {label} heading")
        for m in found:
            middle = sum(m.span()) / 2
            nearest = min(range(layout.columns), key=lambda i: abs(sum(spans[i]) / 2 - middle))
            if nearest != column:
                raise Refused(f"the {label} heading is over column {nearest + 1}, expected {column + 1}")


def parse(
    text: str, layout: Layout, names: dict[str, str | None], fiscal_year: str, quarter: str
) -> dict[str, tuple[float, float]]:
    """symbol -> (NPL %, CAR %) for every listed lender in one table, or Refused."""
    # Institutions under NRB's control have a table of their own below the main one; none is listed.
    lines = re.split(r"Problematic", text)[0].splitlines()
    rows = [line for line in lines if ROW.match(line)]
    if not rows:
        raise Refused("no institution rows")

    header = lines[: lines.index(rows[0])]
    # Q4 ends in the fiscal year's second Bikram Sambat year.
    year = int(fiscal_year[:4]) + (quarter == "Q4")
    if not re.search(rf"as on ({MONTHS[quarter]}) end,? {year}\b", key(" ".join(header)), re.IGNORECASE):
        raise Refused(f"the heading does not say it is {quarter} {fiscal_year}")
    check_header(header, rows[0], layout)

    symbols = {key(name): symbol for name, symbol in names.items()}
    out: dict[str, tuple[float, float]] = {}
    seen: set[str] = set()
    loans = bad_loans = 0.0
    for line in rows:
        name, figures = cells(line, layout)
        if key(name) not in symbols:
            raise Refused(f"unknown institution {name!r}")
        if key(name) in seen:
            raise Refused(f"{name} appears twice")
        seen.add(key(name))
        try:
            core, fund, ccar, car, loan, npl = (
                number(figures[i])
                for i in (layout.core, layout.fund, layout.ccar, layout.car, layout.loan, layout.npl)
            )
        except Refused as e:
            raise Refused(f"{name}: {e}") from e
        if not 0 <= npl <= 100:
            raise Refused(f"{name}: NPL {npl} is out of bounds")
        if not -200 <= car <= 100:
            raise Refused(f"{name}: CAR {car} is out of bounds")
        # Both ratios divide by the same risk-weighted assets, so CAR / CCAR = total fund / core capital.
        if abs(car * core - ccar * fund) > 0.01 * (abs(core) + abs(fund)):
            raise Refused(f"{name}: CAR {car} does not follow from its capital and CCAR {ccar}")
        loans += loan
        bad_loans += loan * npl
        if symbol := symbols[key(name)]:
            out[symbol] = (npl, car)
    if missing := symbols.keys() - seen:
        raise Refused(f"missing: {', '.join(sorted(missing))}")

    totals = [line for line in lines if re.match(rf"\s*{layout.total}\s", line)]
    if len(totals) != 1:
        raise Refused(f"{len(totals)} {layout.total!r} rows, expected 1")
    printed = number(cells(totals[0], layout)[1][layout.npl])
    # Both sides are rounded to two decimals, so they can differ by 0.01.
    if abs(bad_loans / loans - printed) > 0.0101:
        raise Refused(f"loan-weighted NPL is {bad_loans / loans:.3f}, the table prints {printed}")
    return out


def poppler(*args: str) -> str:
    return subprocess.run(args, check=True, capture_output=True, text=True).stdout


def fetch(url: str) -> tuple[str, str]:
    """The table's text and the day its PDF was made, which NRB does not print."""
    request = urllib.request.Request(url, headers={"User-Agent": "Mozilla/5.0"})
    with urllib.request.urlopen(request, timeout=60) as res:
        body = res.read()
    if not body.startswith(b"%PDF"):
        raise Refused("the URL did not serve a PDF")
    with tempfile.NamedTemporaryFile(suffix=".pdf") as f:
        f.write(body)
        f.flush()
        # Raw, so the date is the one in NRB's own time zone.
        made = re.search(r"CreationDate:\s+D:(\d{4})(\d\d)(\d\d)", poppler("pdfinfo", "-rawdates", f.name))
        if not made:
            raise Refused("the PDF has no creation date")
        return poppler("pdftotext", "-layout", f.name, "-"), "-".join(made.groups())


def merge(old: list[dict[str, str]], new: list[dict[str, str]]) -> list[dict[str, str]]:
    rows = {(r["fiscal_year"], r["quarter"], r["symbol"]): r for r in [*old, *new]}
    return [rows[k] for k in sorted(rows)]


def main() -> int:
    new, refused = [], 0
    for sector, (fiscal_year, quarter, url) in SOURCES.items():
        try:
            text, published = fetch(url)
            metrics = parse(text, LAYOUTS[sector], NAMES[sector], fiscal_year, quarter)
        except (Refused, OSError, subprocess.CalledProcessError) as e:
            print(f"{sector} {quarter} {fiscal_year}: refused, {e}", file=sys.stderr)
            refused += 1
            continue
        print(f"{sector} {quarter} {fiscal_year}: {len(metrics)} lenders, published {published}")
        new += [
            dict(zip(FIELDS, [symbol, fiscal_year, quarter, f"{npl:.2f}", f"{car:.2f}", published, url]))
            for symbol, (npl, car) in metrics.items()
        ]
    if new:
        old = list(csv.DictReader(OUT.open(newline=""))) if OUT.exists() else []
        with OUT.open("w", newline="") as f:
            writer = csv.DictWriter(f, FIELDS, lineterminator="\n")
            writer.writeheader()
            writer.writerows(merge(old, new))
    return 1 if refused else 0


if __name__ == "__main__":
    sys.exit(main())
