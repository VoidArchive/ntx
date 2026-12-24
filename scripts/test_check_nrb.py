"""Run: python3 scripts/test_check_nrb.py"""

import json
import os

from check_nrb import PAGES, SITE, new_tables, open_issues
from fetch_nrb import SOURCES

OLD = {"commercial": f"{SITE}/bsd/2083-84-mid-october-2026/"}
OLD_DEV = f"{SITE}/fisd/asar-end-2083-summary-development-banks/"
OLD_FIN = f"{SITE}/fisd/asar-end-2083-summary-finance-companies/"
NEW_DEV = f"{SITE}/fisd/ashoj-end-2083-summary-development-banks/"
NEW_FIN = f"{SITE}/fisd/ashoj-end-2083-summary-finance-companies/"
SHARED = {"development": OLD_DEV, "finance": OLD_FIN}


def page(*urls):
    menu = f'<a target="" href="{SITE}/departments/bsd/">Bank</a><a target="" href="{SITE}/departments/fisd/">FI</a>'
    return menu + "\n".join(f'<li>\n<a href="{url}" target="_blank">Table &#8211; {i}</a></li>' for i, url in enumerate(urls))


def test_nothing_new():
    older = f"{SITE}/bsd/2082-83-mid-july-2026/"
    assert new_tables(page(OLD["commercial"], older), "bsd", OLD) == ({}, [])
    assert new_tables(page(OLD_FIN, OLD_DEV), "fisd", SHARED) == ({}, [])


def test_a_new_commercial_table_linked_twice_is_reported_once():
    new = f"{SITE}/bsd/2083-84-mid-january-2027/"
    found = new_tables(page(new, new, OLD["commercial"]), "bsd", OLD)
    assert found == ({new: ("Table – 0", ["commercial"])}, [])


def test_shared_page_gives_a_table_to_its_own_class():
    found = ({NEW_FIN: ("Table – 0", ["finance"])}, [])
    assert new_tables(page(NEW_FIN, OLD_FIN, OLD_DEV), "fisd", SHARED) == found
    updated = {"development": NEW_DEV, "finance": OLD_FIN}
    assert new_tables(page(NEW_FIN, NEW_DEV, OLD_FIN, OLD_DEV), "fisd", updated) == found


def test_an_oddly_named_table_is_reported_once_for_both_classes():
    for slug in ("summary-2083", "development-banks-and-finance-companies"):
        odd = f"{SITE}/fisd/{slug}/"
        found = new_tables(page(odd, OLD_FIN, OLD_DEV), "fisd", SHARED)
        assert found == ({odd: ("Table – 0", ["development", "finance"])}, [])


def test_a_missing_known_url_is_an_error_for_its_class_only():
    new, errors = new_tables(page(NEW_FIN, OLD_FIN), "fisd", SHARED)
    assert list(new) == [NEW_FIN]
    assert errors == [f"development: {OLD_DEV} is not among the 2 tables listed"]
    assert len(new_tables("<html>Just a moment</html>", "bsd", OLD)[1]) == 1


def test_opens_one_issue_per_table_and_never_a_second():
    os.environ["GITHUB_REPOSITORY_OWNER"] = "owner"
    for labels, label in (([{"name": "ready-for-human"}], ["--label", "ready-for-human"]), ([], [])):
        created = []

        def gh(*args):
            if args[:2] == ("issue", "create"):
                created.append(args)
                return "https://github.com/issue/2\n"
            return json.dumps([{"body": f"Class: finance\nLink: {NEW_FIN}\n"}] if args[0] == "issue" else labels)

        open_issues({NEW_FIN: ("Known", ["finance"]), NEW_DEV: ("New", ["development"])}, gh)
        (args,) = created
        assert args[3] == "New NRB table, development: New"
        assert NEW_DEV in args[5].split(), "the next run looks the URL up as one word of the body"
        assert list(args[6:]) == ["--assignee", "owner", *label]


def test_every_class_in_sources_is_watched_under_its_own_department():
    watched = {s: department for department, (_, sectors) in PAGES.items() for s in sectors}
    assert watched.keys() == SOURCES.keys()
    for sector, (_, _, url) in SOURCES.items():
        assert url.startswith(f"{SITE}/{watched[sector]}/")


if __name__ == "__main__":
    for name, fn in list(globals().items()):
        if name.startswith("test_"):
            fn()
            print("ok", name)
