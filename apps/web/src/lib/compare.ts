import type { ScreenerRow } from '#lib/gen/ntx/v1/company_pb.js';
import type { Quarter } from '#lib/gen/ntx/v1/story_pb.js';
import { basis, usual } from './as-of.js';
import { sectorNames } from './utils.js';

export const MOST = 3; // columns a phone can show without a sideways scroll

export const compareHref = (symbols: string[]) =>
	symbols.length ? `/compare?s=${symbols.map(encodeURIComponent).join(',')}` : '/compare';

// "nabil, GBIME,nabil" asks for NABIL and GBIME.
export const askedSymbols = (s: string | null): string[] => [
	...new Set(
		(s ?? '')
			.toUpperCase()
			.split(/[\s,]+/)
			.filter(Boolean)
	)
];

export interface Figure {
	text: string; // '' when not recorded
	period?: string;
	note?: string; // a second line under the figure
}

// The period a row's label states for its figures: the one more than half of them share, so a
// figure prints its own only when it differs. '' when they do not agree.
export function sharedPeriod(figures: Figure[]): string {
	const periods = figures.filter((f) => f.text).map((f) => f.period ?? '');
	const common = usual(periods);
	return periods.filter((p) => p === common).length * 2 > periods.length ? common : '';
}

const list = (parts: string[]) =>
	parts.length < 2 ? parts.join('') : `${parts.slice(0, -1).join(', ')} and ${parts.at(-1)}`;

// Whether the PEs rest on the same quarters, in one line; '' when they do.
export function peBasisNote(rows: ScreenerRow[]): string {
	const priced = rows.filter((r) => r.pe !== undefined);
	if (new Set(priced.map((r) => r.period)).size < 2) return '';
	const each = list(priced.map((r) => `${r.symbol} on ${basis(r.period)}`));
	return `These PEs cover different periods: ${each}.`;
}

// A PE, PB or yield is only as new as its close, so different closing days are named.
export function closeNote(rows: ScreenerRow[]): string {
	const closed = rows.filter((r) => r.closeDate);
	if (new Set(closed.map((r) => r.closeDate)).size < 2) return '';
	const each = list(closed.map((r) => `${r.symbol} on ${r.closeDate}`));
	return `The latest closes are from different days: ${each}. Each PE, PB, yield and market cap uses its own.`;
}

export function sectorNote(rows: ScreenerRow[]): string {
	if (new Set(rows.map((r) => r.sector)).size < 2) return '';
	const each = list(rows.map((r) => `${r.symbol} is in ${sectorNames[r.sector] ?? 'Others'}`));
	return `${each}, so a check against the sector median reads a different median for each sector.`;
}

// The newest quarter's own profit and the same quarter a year earlier.
export function profits(quarters: Quarter[]): { now?: Quarter; before?: Quarter } {
	const now = quarters.at(-1);
	if (!now) return {};
	const start = parseInt(now.fiscalYear);
	const year = `${start - 1}/${String(start % 100).padStart(2, '0')}`;
	const period = now.period.replace(now.fiscalYear, year);
	return { now, before: quarters.find((q) => q.period === period) };
}
