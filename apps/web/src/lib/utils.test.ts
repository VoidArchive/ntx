import { describe, expect, it } from 'vitest';
import { at, formatLarge, pricesWithin, symbolList, yearChange } from './utils.js';

describe('symbolList', () => {
	const companies = [
		{ symbol: 'NABIL', name: 'Nabil Bank Limited' },
		{ symbol: 'GBIME', name: 'Global IME Bank Limited' },
		{ symbol: 'ABC', name: 'Alpha, Beta and Company' }
	];

	it('reads several symbols, any case, and names the ones it does not know', () => {
		expect(symbolList('nabil, GBIME,', companies)).toEqual({
			found: ['NABIL', 'GBIME'],
			unknown: []
		});
		expect(symbolList('NABIL, GBIMEE', companies)).toEqual({
			found: ['NABIL'],
			unknown: ['GBIMEE']
		});
	});

	it('reads symbols split by spaces only when every word is one', () => {
		expect(symbolList(' nabil  gbime ', companies)).toEqual({
			found: ['NABIL', 'GBIME'],
			unknown: []
		});
		expect(symbolList('nabil bank', companies)).toBeUndefined();
		expect(symbolList('nabil gbimee', companies)).toBeUndefined();
		expect(symbolList('nabil ', companies)).toBeUndefined();
	});

	it('leaves a plain search and a name with a comma alone', () => {
		expect(symbolList('nabil', companies)).toBeUndefined();
		expect(symbolList('alpha, beta', companies)).toBeUndefined();
		expect(symbolList('foo, bar', companies)).toBeUndefined();
	});
});

describe('at', () => {
	// A bank sector: PE from 11.65 to 111.48 with the median at 18.52.
	const range = { low: 11.65, median: 18.52, high: 111.48 };

	it('pins the median at the centre whatever the skew', () => {
		expect(at(range, 18.52)).toBe(50);
	});

	it('spreads the half below the median over the left half', () => {
		expect(at(range, 11.65)).toBe(0);
		expect(at(range, 16.29)).toBeCloseTo(33.8, 1);
	});

	it('spreads the half above the median over the right half', () => {
		expect(at(range, 111.48)).toBe(100);
		expect(at(range, 65)).toBeCloseTo(75, 1);
	});

	it('clamps outside the range and sits at the centre when a half is flat', () => {
		expect(at(range, 5)).toBe(0);
		expect(at(range, 500)).toBe(100);
		expect(at({ low: 2, median: 2, high: 4 }, 2)).toBe(50);
	});
});

const closes = (...rows: [string, number][]) =>
	rows.map(([businessDate, close]) => ({ businessDate, close }));

describe('pricesWithin', () => {
	// Newest first, as the API sends them; 2026-12-21 is a Monday.
	const prices = closes(
		['2026-12-21', 540],
		['2026-12-18', 530],
		['2026-12-14', 520],
		['2026-12-11', 510]
	);
	const dates = (days: number) => pricesWithin(prices, days).map((p) => p.businessDate);

	it('counts calendar days back from the last close, not rows', () => {
		expect(dates(7)).toEqual(['2026-12-14', '2026-12-18', '2026-12-21']);
	});

	it('keeps the previous close when the range holds one session', () => {
		expect(dates(1)).toEqual(['2026-12-18', '2026-12-21']);
	});

	it('keeps everything for 0 and copes with one price or none', () => {
		expect(dates(0)).toHaveLength(4);
		expect(pricesWithin(prices.slice(0, 1), 30)).toHaveLength(1);
		expect(pricesWithin([], 30)).toEqual([]);
	});
});

describe('yearChange', () => {
	it('ignores closes older than 365 days', () => {
		const prices = closes(['2026-12-23', 555], ['2025-12-24', 500], ['2025-06-23', 100]);
		expect(yearChange(prices)).toEqual({
			percent: expect.closeTo(11, 5),
			from: '2025-12-24',
			to: '2026-12-23'
		});
	});

	it('gives nothing when the history starts well inside the year', () => {
		expect(yearChange(closes(['2026-12-23', 555], ['2026-03-01', 500]))).toBeUndefined();
		expect(yearChange([])).toBeUndefined();
	});
});

describe('formatLarge', () => {
	it('gives a loss the unit its size has', () => {
		expect(formatLarge(-15_399_249, 1)).toBe('-1.5 Cr');
		expect(formatLarge(15_399_249, 1)).toBe('1.5 Cr');
		expect(formatLarge(-1_500_000_000)).toBe('-1.50 Arba');
	});
});
