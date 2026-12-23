import {
	GateDirection,
	GateKind,
	type BankFigure,
	type Gate
} from '#lib/gen/ntx/v1/portfolio_pb.js';

// Display words for the API's verdicts (GLOSSARY: Triggered / Holds / Needs data).
export const VERDICT: Record<string, string> = {
	triggered: 'Triggered',
	holds: 'Holds',
	watch: 'Watch',
	'needs data': 'Needs data',
	passes: 'Passes',
	'turned away': 'Turned away'
};

// Triggered and Needs data first (spec, section 5); event gates and switched-off gates carry no verdict.
const RANK: Record<string, number> = { triggered: 0, 'needs data': 1, watch: 2, holds: 3 };
export const byVerdict = (a: { verdict: string }, b: { verdict: string }) =>
	(RANK[a.verdict] ?? 4) - (RANK[b.verdict] ?? 4);

// An event gate has no verdict; a metric gate without one was not run (its switch is off).
// A gate is a warning, so one that has not fired is not said to hold.
export const verdictOf = (g: Gate) =>
	g.verdict === 'holds' ? 'Not triggered' : (VERDICT[g.verdict] ?? (isEvent(g) ? '' : 'Not run'));

export const isEvent = (g: Gate) => g.kind === GateKind.EVENT;

export const metrics = [
	{ value: 'eps', label: 'EPS' },
	{ value: 'pe', label: 'PE' },
	{ value: 'roe', label: 'ROE' },
	{ value: 'book_value', label: 'Book value' },
	{ value: 'cash_dividend_percent', label: 'Cash dividend %' },
	{ value: 'bonus_percent', label: 'Bonus %' },
	{ value: 'promoter_percent', label: 'Promoter holding %' },
	{ value: 'weight_percent', label: 'Weight %' },
	{ value: 'drawdown_percent', label: 'Drawdown %' },
	{ value: 'npl_percent', label: 'NPL %' },
	{ value: 'car_percent', label: 'CAR %' },
	{ value: 'loan_growth_percent', label: 'Loan growth %' },
	{ value: 'distributable_profit', label: 'Distributable profit' }
];

export const directions = [
	{ value: GateDirection.ABOVE, label: 'above' },
	{ value: GateDirection.BELOW, label: 'below' },
	{ value: GateDirection.NOT_BELOW_PRIOR, label: 'not below the prior period' },
	{ value: GateDirection.NOT_ABOVE_PRIOR, label: 'not above the prior period' }
];

export function figure(v: number | undefined, unit: string) {
	if (v === undefined) return 'not recorded';
	const n = v.toLocaleString('en-NP', { maximumFractionDigits: 2 });
	return unit === 'Rs' ? `Rs ${n}` : `${n}${unit}`;
}

// A lender's figures as table rows, one per quarter and source, so no figure sits beside a link
// it did not come from.
export function byFiling(figures: BankFigure[]) {
	const rows = new Map<string, { key: string; from: BankFigure; values: Map<string, number> }>();
	for (const f of figures) {
		const key = `${f.period}, ${f.sourceName}`;
		if (!rows.has(key)) rows.set(key, { key, from: f, values: new Map() });
		rows.get(key)?.values.set(f.metric, f.value);
	}
	return [...rows.values()];
}

// A lender's figures in one line per quarter and source: "NPL 1.08% · CAR 12.37%" over
// "Q1 2083/84, Nepal Rastra Bank".
export function bySource(figures: BankFigure[]) {
	const lines = new Map<string, { source: string; period: string; url: string; text: string }>();
	for (const f of figures) {
		const source = `${f.period}, ${f.sourceName}`;
		const value =
			f.unit === 'Rs' ? `Rs ${(f.value / 1e7).toFixed(2)} crore` : figure(f.value, f.unit);
		const text = `${f.label} ${value}`;
		const line = lines.get(source);
		if (line) line.text += ` · ${text}`;
		else lines.set(source, { source, period: f.period, url: f.sourceUrl, text });
	}
	return [...lines.values()];
}
