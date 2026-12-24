# NTX

A company snapshot and screener for the Nepal Stock Exchange. Every page opens with what the data says, in prose, with the period and source beside every number.

## Language

### Story

**Claim**:
One sentence computed from a company's rows, carrying its value, period, source and a link to its evidence.
_Avoid_: statement, finding, insight, summary

**Check**:
A published rule with a threshold, evaluated for a company to a verdict of Holds, Watch or Needs more history.
_Avoid_: test, rule (for the verdict), score, pass/fail, signal

**Holds / Watch**:
The two verdicts of a Check. Holds means the rule is satisfied; Watch means it is not. Neither is a recommendation.
_Avoid_: pass, fail, buy, sell, bullish, bearish

**Finding**:
The one sentence that says why a Check is on Watch, with the figure, what it was compared with and the period: "PB is 1.69x, above the sector median of 1.56x (Q1 2083/84)." A Check that holds or needs more history has one only where its rule or verdict would mislead: a loss that narrowed, or a loss that leaves no PE.
_Avoid_: reason, failure, warning

**Quality**:
One letter, A to D, for how a company's own results read, from the Checks that count towards it: six for every company, and two more for a Lender, one more for an insurer or a hydro company. A when all could be judged and none is on Watch, B for one on Watch or a clean record with something unjudged, C for two or three, D for four or more. Never above C for a Lender whose NPL is 5% or more, or after a loss over the last four quarters. Says nothing about the price (ADR 0008). "Rating" in field names and tables.
_Avoid_: score, grade, signal, buy, sell

**Not enough data**:
What stands in place of a Quality letter when three or more of its Checks cannot be judged, the latest filing is more than two quarters behind, or a hydro company has no plant running. Always shown with its reason; it is not a low letter.
_Avoid_: unrated, not rated, D

**Price label**:
Low, fair or high: the median of the company's PE and PB, each against the sector's median and its own three-year median, at 0.80 or less, between, or at 1.25 or more. Allows for a bonus that is not yet in the filed share count. None when the last trade is more than 30 days old. Says nothing about Quality, and is not a recommendation.
_Avoid_: cheap, expensive, undervalued, overvalued

**Checked**:
How many of the Checks that count towards Quality could be judged, "7 of 8 checked".
_Avoid_: coverage (as the display word), confidence

**Axis**:
One of the five groups a Check belongs to, named by the story engine: Value, Past, Health, Dividend, Ownership. Each is a company page section and one arm of the Snowflake, whose length is the axis's share of Holds among all its Checks.
_Avoid_: category, pillar, dimension

**Trailing EPS**:
The sum of a company's last four quarter-only profits over its current shares, when those four quarters are consecutive. Every PE the engine and the screener compute uses it where it exists and the exchange's annualized EPS otherwise; a figure priced this way names its span, "4Q to Q1 2083/84".
_Avoid_: TTM (in prose), run-rate

**Strip**:
The story engine's range for one ratio (low, median, high and count), given twice: over the sector and over the company's own three years. The web draws only the median, as a dashed line on the question chart, never the bar.
_Avoid_: gauge, meter, range bar

**Story**:
The ordered claims, checks and strips for one company, as returned by the story engine.
_Avoid_: narrative, analysis, report

**Provenance**:
The period, published date and source filing attached to a figure. A figure without provenance is not shown.
_Avoid_: citation, metadata

### Personal

**Gate**:
One of the owner's own written break conditions for a holding, evaluated against a filing to a verdict of Triggered, Holds or Needs data, shown with the value, the threshold and the source. A Gate is the owner's rule, never NTX's view, and is distinct from a published Check.
_Avoid_: signal, sell trigger (as the display word), alert, recommendation

**Candidates**:
Every listed company read against the owner's rules, in one of three states: passes, needs data, or turned away. The rules are not held, rated at least the minimum, the Dividend record check holding, sector headroom after a minimum entry, one hydro per basin, PE within a multiple of the sector median, and for a Lender the owner's NPL ceiling, CAR floor and distributable profit above zero, read from the Lender's bank figures. A list of what the rules admit, not a ranking of what to buy.
_Avoid_: picks, recommendations, ideas, best buys

**Lender**:
A company in the Commercial Banks, Development Banks, Finance or Microfinance sector. The lender rules apply to it and to nothing else; a Lender missing a ruled figure for its latest filed quarter is Needs data among the Candidates and never passes, whatever an older quarter says.
_Avoid_: bank (for the four sectors together), financial institution, BFI

**NPL**:
Non-performing loans over a Lender's total loans, as a percentage, gross of provisions, as Nepal Rastra Bank publishes it for each institution. Shown with its own quarter, which can trail the latest filing. The published Check on it holds below 5%. The owner's NPL ceiling and Gates read it too, for any quarter the owner typed no NPL for.
_Avoid_: net NPL, bad loans (as the display word), NPA

**Bank figure**:
One figure of a Lender for one quarter: NPL, capital ratio, loan growth or distributable profit. The owner types it from the filing, or, for NPL and capital ratio only, Nepal Rastra Bank publishes it. For the same quarter the typed figure wins, figure by figure, and the holding's company page lists both. It always shows its quarter and who gave it, "Nepal Rastra Bank" or "you typed".
_Avoid_: bank row (for what is shown), bank data

**Capital ratio**:
A Lender's total capital fund (Tier 1 and Tier 2) over its risk-weighted assets, as a percentage, as Nepal Rastra Bank publishes it; CAR in field names and tables. Negative when losses exceed capital.
_Avoid_: core capital ratio, CCAR, solvency

**Turned away**:
A company the owner's rules do not admit, always with the rule that turned it away and its figure in one sentence: "NPL 7.64% above the 5% ceiling, Q1 2083/84". Every rejection is explainable without reading the code.
_Avoid_: rejected, failed, excluded

**Behind**:
A company whose latest filing is older than the newest quarter its sector has filed, so its PE is priced on the older period. A mark beside the figure, not a rule; a quarter that has not ended does not count as the sector's newest.
_Avoid_: stale, outdated, late

**Goal**:
The rupee amount in Rules the book is measured against. Shown with a projected range, from contributions at flat prices to contributions plus the book's own money-weighted return since its first transaction, assumptions stated. The return, its date and the band wait until the money paid in is a year old on average. Arithmetic, never a forecast.
_Avoid_: target, forecast, projection (as the display word), expected date

**Triggered / Holds / Needs data**:
The three verdicts of a Gate. Triggered means the owner's condition is met for the required consecutive periods, against a fixed threshold or against the previous period's own figure (a ratchet); Holds, shown as "Not triggered", means it is not; Needs data means the figure or its provenance is missing. Every verdict names the period it was evaluated against.
_Avoid_: fired, breached, sell, pass, fail

**Holding**:
A company or mutual fund the owner tracks, with its thesis, gates and dated notes, in one of three states: Build toward a target, Hold, or Frozen with a reason and a review date. A watched company is a Holding with no shares.
_Avoid_: position (as the stored concept), watchlist item, portfolio entry

**Profit or loss**:
What the shares still held are worth at the latest close, or a fund's units at its NAV, less what they cost at the weighted average cost. In rupees and as a percentage of that cost. Bonus shares recorded at no price lower the average cost, so they count. Past sales, cash dividends, and the fee and tax on a future sale are not in it. Without a price or a cost it is not shown as zero: the reason stands in its place.
_Avoid_: return, gain (as the display word), performance

**Order sheet**:
The month's proposed purchases: the budget scaled by where the index sits in its own year (once its closes cover one), split across Build holdings under their caps, in whole lots of ten, with the remainder carried. A proposal the owner confirms, never an order placed.
_Avoid_: trade list, buy list, plan (for the month's sheet)

### Periods

**Fiscal year**:
A Nepali financial year running Shrawan 1 to Ashadh end (mid-July to mid-July), written in Bikram Sambat as `2083/84`. The exchange's Gregorian-span form (`2026-2027`) is stored but never displayed.
_Avoid_: FY as a display form, calendar year

**Quarter**:
One of Q1 to Q4 of a fiscal year. Q1 is Shrawan to Ashwin, the monsoon quarter.
_Avoid_: First Quarter (display form)

**Year-to-date**:
The cumulative figure the exchange publishes for a quarter, from Shrawan 1 to that quarter's end. The exchange's quarterly profit is year-to-date for most companies; a few file each quarter on its own (`docs/data.md`).

**Quarter-only**:
A figure for a single quarter, derived as this quarter's year-to-date minus the previous quarter's in the same fiscal year, or as filed for a company that files each quarter on its own. Not recorded for a year whose basis is unclear.

**Annualized EPS**:
The exchange's published quarterly EPS, scaled to a full year. A filed EPS that was never scaled is not called annualized. For hydropower this overstates after the monsoon quarter.

### Market

**Payout**:
A fiscal year's distribution to shareholders: bonus shares, cash dividend and rights, each as a percentage of par. A notice that carries no figure, and any year before the company's first stored notice, is "not recorded", never "no payout".
_Avoid_: dividend (when bonus is included)

**Bonus-adjusted return**:
A fiscal year's return counting the bonus shares and cash that went ex during it, which are the previous fiscal year's payout, excluding rights. Not recorded when that payout is not.

**Sector median**:
The median of a ratio across a sector's listed companies. For PE, companies with non-positive earnings are excluded and the count is stated.

**ROE**:
Trailing EPS over the latest filing's book value per share, as a percentage; annualized EPS stands in where trailing does not exist. Unset without book value.
_Avoid_: return on equity from the income statement (the filings do not carry total equity)

**Market day**:
One trading day's summary: index close, turnover, traded shares, transactions, and the advances, declines and unchanged derived from that day's price rows.

**Notice**:
A dividend or corporate-action announcement as published by the exchange: headline, body and filing, stored verbatim.

### Hydro

**Plant**:
One generating site of a listed hydropower company: its name, river, basin, district, capacity in MW, coordinates and status (operating or under construction). A company may have several.
_Avoid_: project (for a built plant), station, site

**River**:
The named river a plant's intake is on, as the licence names it (Tamakoshi, Trishuli, Kabeli). Two plants on different tributaries are on different rivers even when they share a basin.
_Avoid_: stream, khola (as a separate concept)

**Basin**:
One of nine drainage basins of Nepal: Koshi, Gandaki, Karnali, Mahakali, Bagmati, Kamala, West Rapti (including Tinau), Babai, Kankai (including Mechi). Every river belongs to exactly one basin; a river outside the list is an error in the plant table, not a tenth basin. Colouring, basin state and the one-hydro-per-basin rule work at this level, never at the river level.
_Avoid_: watershed, catchment, region

**Reading**:
One day's rain and river discharge at a plant's coordinates, carrying its date and source. Only past and current days are readings; a forecast is not a reading.
_Avoid_: forecast, observation, data point

**Plant state / Basin state**:
A plant's state is Normal, Heavy rain or High discharge, from two published rules: the day's rain on the DHM 24-hour scale (heavy from 50 mm), and the day's discharge against the plant's own record (high above its 95th percentile); it is Unknown when either figure is missing and the other is not over its line. Discharge is modelled, not gauged. Where the plant's 95th percentile could not make its rated MW even with a 1,000 m drop, the model grid misses the river: that plant's discharge is not usable, only its rain counts, and it is Unknown on a day without heavy rain. A basin's state is the worst known state among its plants. Neither is an alert or a prediction.
_Avoid_: alert, warning, risk level, flood
