import { describe, expect, it } from 'vitest';
import { basis, differs, usual, usualDates } from './as-of.js';

const shared = { period: '4Q to Q1 2083/84', closeDate: '2026-12-23' };

describe('usual', () => {
	it('is the most frequent recorded value, the later one on a tie', () => {
		expect(usual(['2026-12-23', '', '', '', '2026-12-23', '2026-12-24'])).toBe('2026-12-23');
		expect(usual(['2026-12-22', '2026-12-23'])).toBe('2026-12-23');
		expect(usual(['', ''])).toBe('');
	});
});

describe('differs', () => {
	const common = usualDates([shared, shared, { period: 'Q1 2083/84', closeDate: '2026-09-30' }]);

	it('is silent on a row that shares both dates', () => {
		expect(differs(shared, common, true)).toBe('');
	});

	it('names an old close, another span and a missing date', () => {
		expect(differs({ ...shared, closeDate: '2026-09-30' }, common, true)).toBe('close 2026-09-30');
		expect(differs({ ...shared, period: '4Q to Q4 2082/83' }, common, true)).toBe(
			'4Q to Q4 2082/83'
		);
		expect(differs({ ...shared, period: 'Q1 2083/84' }, common, true)).toBe(
			'Q1 2083/84, annualized'
		);
		expect(differs({ ...shared, period: 'Q1 2083/84' }, common, false)).toBe('Q1 2083/84');
		expect(differs({ period: '', closeDate: '' }, common, false)).toBe(
			'period not recorded · close not recorded'
		);
	});
});

describe('basis', () => {
	it('spells out the span', () => {
		expect(basis(shared.period)).toBe('four quarters to Q1 2083/84');
		expect(basis('Q1 2083/84')).toBe('Q1 2083/84, annualized');
	});
});
