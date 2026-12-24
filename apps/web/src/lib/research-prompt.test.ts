import { create, type MessageInitShape } from '@bufbuild/protobuf';
import { describe, expect, it } from 'vitest';
import { CompanySchema, Sector } from './gen/ntx/v1/common_pb.js';
import { GetCompanyStoryResponseSchema } from './gen/ntx/v1/story_pb.js';
import { researchPrompt } from './research-prompt.js';

const FILING = 'https://www.nepalstock.com.np/q1.pdf';
const NRB = 'https://www.nrb.org.np/bsd/';

// Every rendered prompt also has to be free of the marks a missing field leaves behind.
function render(
	symbol: string,
	name: string,
	sector: Sector,
	story?: MessageInitShape<typeof GetCompanyStoryResponseSchema>
) {
	const text = researchPrompt(
		create(CompanySchema, { symbol, name, sector }),
		story && create(GetCompanyStoryResponseSchema, story)
	);
	expect(text).not.toMatch(/undefined|null|NaN|\.\.| {2}|^- *$|\(\)/m);
	return text;
}

describe('researchPrompt', () => {
	it('gives a bank its checks in two lists, dated NPL and each source once', () => {
		const text = render('NABIL', 'Nabil Bank Limited', Sector.COMMERCIAL_BANK, {
			lastFiling: 'Q1 2083/84',
			quote: { close: 555, businessDate: '2026-12-23' },
			rating: { letter: 'A', holds: 8, evaluated: 8, total: 8, coverage: '8 of 8 checked' },
			price: { label: 'fair', text: 'At Rs 555.00 on 2026-12-23, PE is 17.25x.' },
			claims: [
				{ text: 'Profit is up 45.4% on Q1 2082/83.', period: 'Q1 2083/84', source: FILING },
				{ text: 'PE is 17.25x.', period: 'Q1 2083/84', source: FILING },
				{ text: 'It paid out.', period: 'FY 2082/83' }
			],
			pricedEps: { value: 32.17, period: '4Q to Q1 2083/84' },
			strips: [
				{ ratio: 'pe', value: 17.2527, sector: { median: 17.62363 }, own: { median: 16.1 } },
				{ ratio: 'eps', value: 33.89 },
				{ ratio: 'yield', value: 1.9459 }
			],
			checks: [
				{ name: 'Profit', rule: 'Net profit is above zero.', verdict: 'holds', counts: true },
				{
					name: 'PB against the sector',
					rule: 'PB is below the sector median.',
					verdict: 'watch',
					finding: 'PB is 1.69x, above the sector median of 1.56x (Q1 2083/84).'
				}
			],
			lenderHealth: {
				period: 'Q1 2083/84',
				sourceUrl: NRB,
				nplPercent: 4.06,
				carPercent: 11.66,
				nplSector: { median: 4.92 },
				carSector: { median: 12.17 }
			}
		});
		expect(text).toContain(`- Close: Rs 555 on 2026-12-23
- Newest filing: Q1 2083/84
- Quality: A, 8 of 8 checked.
- Price against the sector and its own past: fair. At Rs 555.00 on 2026-12-23, PE is 17.25x.
`);
		expect(text).toContain(`What the filings say:
- Profit is up 45.4% on Q1 2082/83. (Q1 2083/84) [S1]
- PE is 17.25x. (Q1 2083/84) [S1]
- It paid out. (FY 2082/83) [source not recorded]

Ratios at that close (PE on EPS of 4Q to Q1 2083/84; PB and EPS from the newest quarterly filing, with EPS scaled to a full year):
- PE: 17.25x, sector median 17.62x, own three-year median 16.1x
- EPS: Rs 33.89, sector median not recorded, own three-year median not recorded
- Dividend yield: 1.95%, sector median not recorded, own three-year median not recorded

Lender health:
- NPL: 4.06%, sector median 4.92% (Q1 2083/84) [S2]
- Capital ratio: 11.66%, sector median 12.17% (Q1 2083/84) [S2]

Checks that count towards Quality:
- Profit: holds. Rule: Net profit is above zero.

Checks shown but not counted:
- PB against the sector: watch. PB is 1.69x, above the sector median of 1.56x (Q1 2083/84).

Sources:
- S1: ${FILING}
- S2: ${NRB}

`);
		expect(text).toContain('EPS, book value, NPL and capital ratio match the source?');
		expect(text).toContain('a rule change by Nepal Rastra Bank?');
	});

	it('warns about the monsoon quarter for hydropower only, without lender figures', () => {
		const text = render('UPPER', 'Upper Tamakoshi', Sector.HYDROPOWER, {
			lastFiling: 'Q1 2083/84'
		});
		expect(text).toContain('- Q1 is the monsoon, so its annualized EPS overstates the year.');
		expect(text).toContain('EPS and book value match the source?');
		expect(text).not.toMatch(/Lender health|NPL/);
		expect(render('NABIL', 'Nabil', Sector.COMMERCIAL_BANK)).not.toContain('monsoon');
	});

	it('points an insurer at its own risks', () => {
		expect(render('NLIC', 'Nepal Life', Sector.LIFE_INSURANCE, {})).toContain(
			'look first at claims, reserves, premium growth and paid-up capital.'
		);
	});

	it('gives the reasons when there is no letter and no price label', () => {
		const text = render('NEW', 'New Company', Sector.OTHERS, {
			rating: { total: 6, coverage: '0 of 6 checked', reason: 'No quarterly filing is recorded.' },
			price: { text: 'No price label: no close is recorded.' },
			checks: [{ name: 'Profit', rule: 'Net profit is above zero.', verdict: 'needs more history' }]
		});
		expect(text).toContain(
			'- Quality: Not enough data, 0 of 6 checked. No quarterly filing is recorded.\n' +
				'- Price against the sector and its own past: No price label: no close is recorded.\n'
		);
		expect(text).toContain('- Profit: needs more history. Rule: Net profit is above zero.');
		expect(text).toContain('Ratios at that close (PB and EPS from');
	});

	it('names what is missing without a story', () => {
		const text = render('NABIL', 'Nabil Bank Limited', Sector.COMMERCIAL_BANK);
		expect(text).toContain(`- Close: not recorded
- Newest filing: not recorded
- Quality: not recorded
- Price against the sector and its own past: not recorded
`);
		expect(text).toContain('- NPL: not recorded\n- Capital ratio: not recorded\n');
		expect(text).toContain('Sources:\n- not recorded\n');
		expect(text).toContain('happened since the newest filing you can find: a newer filing');
	});
});
