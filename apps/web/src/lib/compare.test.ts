import { create } from '@bufbuild/protobuf';
import { describe, expect, it } from 'vitest';
import {
	askedSymbols,
	closeNote,
	compareHref,
	peBasisNote,
	profits,
	sectorNote,
	sharedPeriod
} from './compare.js';
import { Sector } from './gen/ntx/v1/common_pb.js';
import { ScreenerRowSchema } from './gen/ntx/v1/company_pb.js';
import { QuarterSchema } from './gen/ntx/v1/story_pb.js';

const row = (symbol: string, period: string, pe?: number, sector = Sector.COMMERCIAL_BANK) =>
	create(ScreenerRowSchema, { symbol, period, pe, sector });
const nabil = row('NABIL', '4Q to Q1 2083/84', 17.25);
const gbime = row('GBIME', 'Q1 2083/84', 12.72);

describe('the URL', () => {
	it('reads symbols in any case, once each, and writes them back', () => {
		expect(askedSymbols('nabil, GBIME,,nabil')).toEqual(['NABIL', 'GBIME']);
		expect(askedSymbols(null)).toEqual([]);
		expect(compareHref(['NABIL', 'GBIME'])).toBe('/compare?s=NABIL,GBIME');
		expect(compareHref([])).toBe('/compare');
	});
});

describe('sharedPeriod', () => {
	const at = (...periods: string[]) =>
		sharedPeriod(periods.map((period) => ({ text: '1', period })));
	it('is the period most figures share, or none', () => {
		expect(at('Q1', 'Q1')).toBe('Q1');
		expect(at('Q1', 'Q4', 'Q1')).toBe('Q1');
		expect(at('Q1', 'Q4')).toBe('');
	});
	it('does not count a figure that is not recorded', () => {
		expect(
			sharedPeriod([
				{ text: '', period: 'Q4' },
				{ text: '1', period: 'Q1' }
			])
		).toBe('Q1');
	});
});

describe('notes', () => {
	it('names the periods when the PEs rest on different ones', () => {
		expect(peBasisNote([nabil, gbime])).toBe(
			'These PEs cover different periods: NABIL on four quarters to Q1 2083/84 and GBIME on Q1 2083/84, annualized.'
		);
		expect(peBasisNote([nabil, row('ADBL', '4Q to Q1 2083/84', 17.6)])).toBe('');
		expect(peBasisNote([nabil, row('LOSS', 'Q1 2083/84')])).toBe('');
	});
	it('names the days when the closes differ', () => {
		const on = (symbol: string, closeDate: string) =>
			create(ScreenerRowSchema, { symbol, closeDate });
		expect(closeNote([on('NLO', '2026-09-30'), on('DDBL', '2026-12-23')])).toBe(
			'The latest closes are from different days: NLO on 2026-09-30 and DDBL on 2026-12-23. Each PE, PB, yield and market cap uses its own.'
		);
		expect(closeNote([on('NLO', '2026-12-23'), on('DDBL', '2026-12-23')])).toBe('');
		expect(closeNote([on('NEW', ''), on('DDBL', '2026-12-23')])).toBe('');
	});
	it('names the sectors when they differ', () => {
		expect(sectorNote([nabil, gbime])).toBe('');
		expect(sectorNote([nabil, row('API', '', 1, Sector.HYDROPOWER)])).toBe(
			'NABIL is in Commercial Banks and API is in Hydropower, so a check against the sector median reads a different median for each sector.'
		);
	});
});

describe('profits', () => {
	const quarter = (period: string, profit: number) =>
		create(QuarterSchema, { period, fiscalYear: period.split(' ')[1], profit });
	it('pairs the newest quarter with the same one a year earlier', () => {
		const now = quarter('Q1 2083/84', 2);
		expect(profits([quarter('Q1 2082/83', 1), quarter('Q4 2082/83', 5), now])).toMatchObject({
			now: { profit: 2 },
			before: { profit: 1 }
		});
		expect(profits([now]).before).toBeUndefined();
		expect(profits([])).toEqual({});
	});
});
