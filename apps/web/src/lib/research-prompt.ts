import { Sector, type Company } from '#lib/gen/ntx/v1/common_pb.js';
import type { Check, GetCompanyStoryResponse } from '#lib/gen/ntx/v1/story_pb.js';
import {
	MISSING,
	RATIOS,
	companyUrl,
	recorded,
	sectorName,
	withUnit
} from '#lib/company-export.js';
import { qualityText } from '#lib/rating.js';
import { isLender } from '#lib/utils.js';

const INSURER = {
	oneOff: 'investment gains or a change in reserves',
	risks: 'claims, reserves, premium growth and paid-up capital',
	regulator: 'the Nepal Insurance Authority'
};
const LENDER = {
	oneOff: 'a write-back of loan provisions or a sale of investments',
	risks: 'bad loans, provisions, the capital ratio and loan growth',
	regulator: 'Nepal Rastra Bank'
};
const OTHER = {
	oneOff: 'a sale of assets or a change in tax',
	risks: 'sales, margins, debt and cash',
	regulator: 'SEBON or the ministry in charge of this business'
};
const FOCUS: Partial<Record<Sector, typeof OTHER>> = {
	[Sector.COMMERCIAL_BANK]: LENDER,
	[Sector.DEVELOPMENT_BANK]: LENDER,
	[Sector.FINANCE]: LENDER,
	[Sector.MICROFINANCE]: LENDER,
	[Sector.LIFE_INSURANCE]: INSURER,
	[Sector.NON_LIFE_INSURANCE]: INSURER,
	[Sector.HYDROPOWER]: {
		oneOff: 'an insurance payout, a late-delivery penalty or a plant shutdown',
		risks: 'river flow, plant outages, power purchase terms, debt and interest',
		regulator: 'the Electricity Regulatory Commission or the Nepal Electricity Authority'
	}
};

const list = (lines: string[]) => lines.map((l) => `- ${l}`).join('\n') || `- ${MISSING}`;
const sentences = (...parts: (string | undefined)[]) => parts.filter(Boolean).join(' ') || MISSING;
const checkLines = (checks: Check[]) =>
	list(checks.map((c) => `${c.name}: ${c.verdict}. ${c.finding || `Rule: ${c.rule}`}`));

// The text a reader pastes into an AI assistant. The claims go in verbatim so it starts from
// what the filings say.
export function researchPrompt(company: Company, story?: GetCompanyStoryResponse): string {
	const lender = isLender(company.sector);
	const focus = FOCUS[company.sector] ?? OTHER;
	const { quote, rating, price, lenderHealth: health } = story ?? {};
	const checks = story?.checks ?? [];

	const urls: string[] = [];
	const source = (url: string | undefined) => {
		if (!url) return `[source ${MISSING}]`;
		if (!urls.includes(url)) urls.push(url);
		return `[S${urls.indexOf(url) + 1}]`;
	};

	const claims = (story?.claims ?? []).map(
		(c) => `${c.text} (${recorded(c.period)}) ${source(c.source)}`
	);
	const ratios = (story?.strips ?? []).map((s) => {
		const { name, unit } = RATIOS[s.ratio] ?? { name: s.ratio, unit: null };
		const [value, sector, own] = [s.value, s.sector?.median, s.own?.median].map((v) =>
			withUnit(v ?? null, unit)
		);
		return `${name}: ${value}, sector median ${sector}, own three-year median ${own}`;
	});
	const healthLine = (name: string, value?: number, median?: number) =>
		health
			? `${name}: ${withUnit(value ?? null, '%')}, sector median ${withUnit(median ?? null, '%')} (${recorded(health.period)}) ${source(health.sourceUrl)}`
			: `${name}: ${MISSING}`;
	const lenderSection = lender
		? `Lender health:
${list([
	healthLine('NPL', health?.nplPercent, health?.nplSector?.median),
	healthLine('Capital ratio', health?.carPercent, health?.carSector?.median)
])}

`
		: '';

	const quality =
		rating &&
		sentences(
			`${[qualityText(rating.letter, rating.reason), rating.coverage].filter(Boolean).join(', ')}.`,
			rating.capReason,
			rating.reason
		);

	return `You are helping me research ${company.name} (${company.symbol}), a company in the ${sectorName(company.sector)} sector of the Nepal Stock Exchange (NEPSE).
Explain what its results show and check the main figures against the filings. Do not give advice, a recommendation or a price target.

## 1. Data from NTX
Full history, all checks and nearby companies: ${companyUrl(company.symbol)}.md
Open it if you can. If you cannot, say so and use the figures below.

- Close: ${quote ? `${withUnit(quote.close, 'Rs')} on ${recorded(quote.businessDate)}` : MISSING}
- Newest filing: ${recorded(story?.lastFiling)}
- Quality: ${recorded(quality)}
- Price against the sector and its own past: ${sentences(price?.label && `${price.label}.`, price?.text)}
- Quality, A to D, is how the company's own results read. It says nothing about the price. "Not enough data" is not a low letter.

What the filings say:
${list(claims)}

Ratios at that close (${story?.pricedEps ? `PE on EPS of ${recorded(story.pricedEps.period)}; ` : ''}PB and EPS from the newest quarterly filing, with EPS scaled to a full year):
${list(ratios)}

${lenderSection}Checks that count towards Quality:
${checkLines(checks.filter((c) => c.counts))}

Checks shown but not counted:
${checkLines(checks.filter((c) => !c.counts))}

Sources:
${list(urls.map((url, i) => `S${i + 1}: ${url}`))}

## 2. Read the figures correctly
- Fiscal years are Nepali: 2082/83 runs from mid-July 2025 to mid-July 2026, and Q1 starts in mid-July.
- Annualized EPS is one filing scaled to a full year. The last four quarters are a better guide.
${company.sector === Sector.HYDROPOWER ? '- Q1 is the monsoon, so its annualized EPS overstates the year.\n' : ''}- After a bonus, the price falls before the filed EPS and book value do, so PE and PB can look too low until the next filing.
- Prices are not adjusted for bonus or rights shares.

## 3. Questions
1. Do the newest profit, EPS${lender ? ', book value, NPL and capital ratio' : ' and book value'} match the source? Show any that differ.
2. Why did profit change from the same quarter last year? Say whether the filing points to a one-off, such as ${focus.oneOff}.
3. What is the most serious risk shown in the filings? For this kind of company look first at ${focus.risks}.
4. What has happened since ${story?.lastFiling || 'the newest filing you can find'}: a newer filing, dividend, rights issue, AGM notice, or a rule change by ${focus.regulator}?
5. Which one or two figures in the next filing would most change this picture?

## 4. How to answer
Start with a summary of at most five sentences in plain English. Then answer the questions in order. End with a table of every figure you used: figure, period, source link.
Keep what the filing says apart from your own reading of it. Write "not found" where you cannot find something, and never guess a figure.`;
}
