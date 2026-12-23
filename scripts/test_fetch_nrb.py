"""Run: python3 scripts/test_fetch_nrb.py"""

from fetch_nrb import LAYOUTS, NAMES, Refused, merge, parse

# Three rows of NRB's finance table for Asar end 2083, spacing kept; the total is theirs alone.
TABLE = """\
                        Key Financial Indicators of Finance Companies (Provisional)
                                 As on Asar end, 2083 ( Mid July 2026)
S.N.  Finance Companies                Paid up    Core       Total      RWE        CCAR    CAR     Deposit     Loan        CD      Net     SLR     Base   Spread  NPL     Deprived Specified
 1 Nepal Finance Limited               778,147    718,017    822,841    3,076,637  23.34%  26.74%  4,535,490   2,708,182   59.24%  57.94%  52.16%  7.59%  4.55%   13.83%  5.09%    14.20%
 7 Janaki Finance Company Limited      690,473    (252,716)  (252,716)  4,116,117  -6.14%  -6.14%  2,315,337   2,162,341   98.57%  37.94%  30.60%  9.80%  4.60%   61.55%  3.78%    27.83%
 9 Unlisted Finance Limited            1,183,471  2,070,342  3,143,840  21,855,030 9.47%   14.38%  22,735,304  19,331,360  84.29%  25.57%  24.38%  5.88%  4.09%   1.55%   5.26%    26.28%
   Total                               2,652,091  2,535,643  3,713,965  29,047,784 8.73%   12.79%  29,586,131  24,201,883  75.21%  34.72%  30.84%  6.49%  4.27%   8.29%   5.78%    23.46%

                              Problematic Finance Companies
 1 Capital Merchant Banking & Finance Ltd.   935,069   159,120   159,120   410,790   38.74   38.74   27,161   663,530   607.84%   100.00%
"""
NAMED = {"Nepal Finance Limited": "NFS", "Janaki Finance  Company limited": "JFL", "Unlisted Finance Limited": None}


def read(text=TABLE, names=NAMED, year="2082/83", quarter="Q4"):
    return parse(text, LAYOUTS["finance"], names, year, quarter)


def refuses(reason, **kwargs):
    try:
        read(**kwargs)
    except Refused as e:
        assert reason in str(e), f"refused for {e}, expected {reason}"
        return
    raise AssertionError(f"not refused: {reason}")


def test_reads_listed_lenders_and_skips_unlisted_ones():
    assert read() == {"NFS": (13.83, 26.74), "JFL": (61.55, -6.14)}


def test_refuses_names_that_do_not_match_one_to_one():
    refuses("missing: gone finance", names={**NAMED, "Gone Finance": "GONE"})
    refuses("unknown institution 'Janaki", names={"Nepal Finance Limited": "NFS"})
    janaki = next(line for line in TABLE.splitlines() if "Janaki" in line)
    refuses("appears twice", text=TABLE.replace(janaki, f"{janaki}\n{janaki}"))


def test_refuses_another_period():
    refuses("does not say it is Q4 2083/84", year="2083/84")
    refuses("does not say it is Q1 2082/83", quarter="Q1")


def test_refuses_unreadable_or_impossible_figures():
    refuses("unreadable row", text=TABLE.replace("61.55%", "6l.55%"))
    refuses("15 figures, expected 16", text=TABLE.replace("61.55%", "      "))
    refuses("is blank", text=TABLE.replace("61.55%", "-     "))
    refuses("NPL 161.55 is out of bounds", text=TABLE.replace(" 61.55%", "161.55%"))
    refuses("CAR 267.4 is out of bounds", text=TABLE.replace("26.74%", "267.4%"))


def test_refuses_figures_that_fail_the_tables_own_arithmetic():
    refuses("the table prints 8.29", text=TABLE.replace("61.55%", "16.55%"))
    refuses("CAR 23.34 does not follow", text=TABLE.replace("26.74%", "23.34%"))
    refuses("0 'Total' rows", text=TABLE.replace("   Total  ", "   Sum    "))


def test_refuses_a_moved_column():
    refuses("NPL heading is over column 13", text=TABLE.replace("Spread  NPL   ", "NPL     Spread"))


def test_every_listed_lender_is_mapped_once():
    symbols = [s for names in NAMES.values() for s in names.values() if s]
    assert len(symbols) == len(set(symbols)) == 98


def test_merge_keeps_other_quarters_and_replaces_the_same_one():
    def row(quarter, npl):
        return {"symbol": "NFS", "fiscal_year": "2082/83", "quarter": quarter, "npl_percent": npl}

    assert merge([row("Q4", "1"), row("Q3", "2")], [row("Q4", "3")]) == [row("Q3", "2"), row("Q4", "3")]


if __name__ == "__main__":
    for name, fn in list(globals().items()):
        if name.startswith("test_"):
            fn()
            print("ok", name)
