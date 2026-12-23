// A table states the close date and filing period most of its rows share once, above it;
// a row prints only what differs, so every figure keeps its date (ADR 0002).
export interface Dated {
	period: string; // "4Q to Q1 2083/84" for four quarters, else the one filing, "Q1 2083/84"; '' without one
	closeDate: string; // "2026-12-23"; '' without one
}

const FOUR_QUARTERS = '4Q to ';

// The most frequent recorded value, the later one on a tie; '' when none is recorded.
export function usual(values: string[]): string {
	const count: Record<string, number> = {};
	for (const v of values) if (v) count[v] = (count[v] ?? 0) + 1;
	return Object.keys(count).reduce(
		(best, v) =>
			!best || count[v] > count[best] || (count[v] === count[best] && v > best) ? v : best,
		''
	);
}

export const usualDates = (rows: Dated[]): Dated => ({
	period: usual(rows.map((r) => r.period)),
	closeDate: usual(rows.map((r) => r.closeDate))
});

// "PE and EPS: four quarters to Q1 2083/84"
export function basis(period: string): string {
	if (!period) return 'period not recorded';
	return period.startsWith(FOUR_QUARTERS)
		? `four quarters to ${period.slice(FOUR_QUARTERS.length)}`
		: `${period}, annualized`;
}

// What a row must say for itself, '' when it shares both dates. `hasEps` because a filing that
// was never scaled to a year has a period and no annualized figure.
export function differs(row: Dated, common: Dated, hasEps: boolean): string {
	const out: string[] = [];
	if (row.period !== common.period) {
		const annualized = hasEps && !row.period.startsWith(FOUR_QUARTERS);
		out.push(
			row.period ? `${row.period}${annualized ? ', annualized' : ''}` : 'period not recorded'
		);
	}
	if (row.closeDate !== common.closeDate)
		out.push(row.closeDate ? `close ${row.closeDate}` : 'close not recorded');
	return out.join(' · ');
}
