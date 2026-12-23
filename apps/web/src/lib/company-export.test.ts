import { create } from '@bufbuild/protobuf';
import { describe, expect, it } from 'vitest';
import { buildCompanyExport, companyJsonLd, toJson, toMarkdown } from './company-export.js';
import { CompanySchema, FundamentalSchema, Sector } from './gen/ntx/v1/common_pb.js';
import { ScreenerRowSchema } from './gen/ntx/v1/company_pb.js';
import { GetCompanyStoryResponseSchema } from './gen/ntx/v1/story_pb.js';

// NABIL on 2026-12-23, trimmed to one row of each kind; the filing URL is shortened.
const FILING = 'https://www.nepalstock.com.np/q1.pdf';
const company = create(CompanySchema, {
	symbol: 'NABIL',
	name: 'Nabil Bank Limited',
	sector: Sector.COMMERCIAL_BANK,
	status: 1
});
const history = [
	create(FundamentalSchema, {
		quarter: 'First Quarter',
		period: 'Q1 2083/84',
		publishedAt: '2026-11-02',
		sourceUrl: FILING
	})
];
const peers = ['KBL', 'NBL', 'GBIME', 'A', 'B', 'C', 'NABIL', 'D', 'E'].map((symbol, i) => ({
	symbol,
	name: symbol,
	pe: 8.5 + i
}));
const story = create(GetCompanyStoryResponseSchema, {
	lastFiling: 'Q1 2083/84',
	filedAt: '2026-11-02',
	syncedAt: '2026-12-23 09:20',
	quote: { close: 555, changePercent: 0.6346, businessDate: '2026-12-23' },
	rating: { letter: 'A', holds: 8, evaluated: 8, total: 8, coverage: '8 of 8 checked' },
	price: { label: 'fair', text: 'At Rs 555.00 on 2026-12-23, PE is 17.25x.' },
	claims: [
		{ kind: 'earnings', text: 'Up 45.4% on Q1 2082/83.', period: 'Q1 2083/84', source: FILING },
		{ kind: 'payout', text: 'It paid out.', period: 'FY 2082/83' }
	],
	strips: [
		{ ratio: 'pe', value: 17.252744093855522, sector: { median: 17.62363, count: 18 } },
		{ ratio: 'yield', value: 1.945945945945946 }
	],
	fiscalYears: [{ year: '2082/83', eps: 28.36, cash: 10.8, payout: 'paid' }],
	quarters: [{ period: 'Q1 2083/84', profit: 2555105000, isMonsoon: true, annualizedEps: 33.89 }],
	peers,
	lenderHealth: {
		period: 'Q1 2083/84',
		publishedDate: '2026-11-27',
		sourceUrl: 'https://www.nrb.org.np/bsd/',
		nplPercent: 4.06,
		carPercent: 11.66,
		nplSector: { median: 4.92, count: 19 },
		carSector: { median: 12.17, count: 19 }
	}
});
const rows = [
	create(ScreenerRowSchema, {
		symbol: 'NABIL',
		period: '4Q to Q1 2083/84',
		closeDate: '2026-12-23'
	})
];
const data = buildCompanyExport(company, history, story, rows);

describe('buildCompanyExport', () => {
	it('dates every ratio and names a missing source', () => {
		expect(data.ratios).toMatchObject([
			{ name: 'PE', period: '4Q to Q1 2083/84', source_url: FILING },
			{ name: 'Dividend yield', period: 'FY 2082/83', source_url: 'not recorded' }
		]);
		expect(data.claims[1].source_url).toBe('not recorded');
	});

	it('carries the reason a letter was capped, and null without one', () => {
		expect(data.rating?.cap_reason).toBeNull();
		const capReason = 'Held at C: NPL 6.49%, Q4 2082/83, is at or above 5%.';
		const capped = create(GetCompanyStoryResponseSchema, {
			rating: {
				letter: 'C',
				holds: 7,
				evaluated: 8,
				total: 8,
				coverage: '8 of 8 checked',
				capReason
			}
		});
		const d = buildCompanyExport(company, history, capped, rows);
		expect(d.rating?.cap_reason).toBe(capReason);
		expect(toMarkdown(d)).toContain(`- Quality: C, 8 of 8 checked. ${capReason} A summary`);
	});

	it('says why there is no letter and no price label', () => {
		const reason = 'No quarterly filing is recorded.';
		const text = 'No price label: fewer than two comparisons can be made.';
		const thin = create(GetCompanyStoryResponseSchema, {
			rating: { total: 6, coverage: '0 of 6 checked', reason },
			price: { text }
		});
		const d = buildCompanyExport(company, history, thin, rows);
		expect(d.rating).toMatchObject({ letter: null, not_enough_data_reason: reason });
		expect(d).toMatchObject({ price_label: null, price_text: text });
		const md = toMarkdown(d);
		expect(md).toContain(`- Quality: Not enough data, 0 of 6 checked. ${reason} A summary`);
		expect(md).toContain(`- Price against the sector and its own past: ${text}\n`);
	});

	it('gives the price label with its sentence', () => {
		expect(data.price_label).toBe('fair');
		expect(toMarkdown(data)).toContain('own past: fair. At Rs 555.00 on 2026-12-23, PE is 17.25x.');
	});

	it('falls back to "not recorded" for the PE period without the screener', () => {
		expect(buildCompanyExport(company, history, story, []).ratios[0].period).toBe('not recorded');
	});

	it('keeps the five nearest peers each way and leaves the company out', () => {
		expect(data.peers.companies.map((p) => p.symbol)).toEqual([
			'NBL',
			'GBIME',
			'A',
			'B',
			'C',
			'D',
			'E'
		]);
		expect(data.peers.sector_company_count).toBe(9);
	});

	it('builds from a company with no filings and no close', () => {
		const empty = buildCompanyExport(company, [], create(GetCompanyStoryResponseSchema), []);
		expect(toMarkdown(empty)).toContain(
			'- Close: not recorded\n- Quality: not recorded\n- Price against the sector and its own past: not recorded\n'
		);
	});
});

describe('formats', () => {
	it('rounds JSON numbers to four decimals and keeps nulls', () => {
		const parsed = JSON.parse(toJson(data));
		expect(parsed.ratios[0].value).toBe(17.2527);
		expect(parsed.ratios[1].sector_median).toBeNull();
	});

	it('prints figures with unit, period and source', () => {
		const md = toMarkdown(data);
		expect(md).toContain(
			`| PE | 17.25x | 4Q to Q1 2083/84 | 17.62x | 18 | not recorded | <${FILING}> |`
		);
		expect(md).toContain(
			'| Q1 2083/84 | Rs 2,555,105,000 | not recorded | Rs 33.89 (monsoon quarter, overstates the year) | not recorded | not recorded |'
		);
		expect(md).toContain(`- Up 45.4% on Q1 2082/83. Period: Q1 2083/84. Source: <${FILING}>`);
	});
});

describe('checks', () => {
	it('gives the finding of a check on watch and says which checks count', () => {
		const finding = 'PB is 1.69x, above the sector median of 1.56x (Q1 2083/84).';
		const checks = [
			{ name: 'PB', rule: 'Below median.', verdict: 'watch', axis: 'value', finding },
			{ name: 'Profit', rule: 'Above zero.', verdict: 'holds', axis: 'past', counts: true }
		];
		const d = buildCompanyExport(
			company,
			[],
			create(GetCompanyStoryResponseSchema, { checks }),
			[]
		);
		expect(d.checks.map((c) => c.finding)).toEqual([finding, null]);
		expect(toMarkdown(d)).toContain(
			`| PB | watch | no | ${finding} | Below median. |\n| Profit | holds | yes | — | Above zero. |`
		);
	});
});

describe('lender health', () => {
	const bare = create(GetCompanyStoryResponseSchema);

	it('prints both figures with median, quarter, date and source', () => {
		expect(toMarkdown(data)).toContain(
			'| NPL | 4.06% | Q1 2083/84 | 4.92% | 19 | 2026-11-27 | <https://www.nrb.org.np/bsd/> |\n' +
				'| Capital ratio (CAR) | 11.66% | Q1 2083/84 | 12.17% | 19 | 2026-11-27 | <https://www.nrb.org.np/bsd/> |'
		);
	});

	it('says "not recorded" for a lender without a row, as from an API that lacks the field', () => {
		const d = buildCompanyExport(company, [], bare, []);
		expect(d.lender_health).toMatchObject({ npl_percent: null, period: 'not recorded' });
		expect(toMarkdown(d)).toContain('| NPL | not recorded | not recorded |');
	});

	it('leaves the section out for a company that does not lend', () => {
		const hydro = create(CompanySchema, { symbol: 'UPPER', sector: Sector.HYDROPOWER });
		const d = buildCompanyExport(hydro, [], bare, []);
		expect(JSON.parse(toJson(d))).not.toHaveProperty('lender_health');
		expect(toMarkdown(d)).not.toContain('Lender health');
	});
});

describe('companyJsonLd', () => {
	it('cannot close its script tag from a company name', () => {
		const name = '</script><script>alert(1)</script>';
		const json = companyJsonLd(create(CompanySchema, { symbol: 'X', name }));
		expect(json).not.toContain('<');
		expect(JSON.parse(json)).toMatchObject({
			'@type': 'Corporation',
			name,
			tickerSymbol: 'XNEP X',
			url: 'https://ntx.anishshrestha.com/company/X'
		});
	});
});
