import {
	CompanyStatus,
	type Company,
	type Fundamental,
	type Sector
} from '#lib/gen/ntx/v1/common_pb.js';
import type { ScreenerRow } from '#lib/gen/ntx/v1/company_pb.js';
import type { GetCompanyStoryResponse } from '#lib/gen/ntx/v1/story_pb.js';
import { qualityText } from '#lib/rating.js';
import { SITE_URL, isLender, sectorNames } from '#lib/utils.js';

// ADR 0002: a period or source the API does not have is named as missing, never left out.
export const MISSING = 'not recorded';
export const recorded = (text: string | undefined) => text || MISSING;

export const NOTICE =
	'Data compiled from NEPSE closing prices and company filings. It is data, not investment advice.';

const RECENT_QUARTERS = 8;
const PEERS_EACH_SIDE = 5;

export const RATIOS: Record<string, { name: string; unit: string; basis: string }> = {
	pe: {
		name: 'PE',
		unit: 'x',
		basis:
			'Latest close over EPS. A period starting "4Q to" means trailing four-quarter EPS, otherwise the annualized EPS as filed. There is no PE when EPS is not positive. The sector median covers profitable companies only.'
	},
	pb: {
		name: 'PB',
		unit: 'x',
		basis: 'Latest close over book value per share in the latest quarterly filing.'
	},
	eps: {
		name: 'EPS',
		unit: 'Rs',
		basis:
			'As filed for the quarter, scaled to a full year by the exchange. No value when the filing was not scaled.'
	},
	yield: {
		name: 'Dividend yield',
		unit: '%',
		basis: 'Cash dividend of the period over the latest close.'
	}
};

const LENDER_BASIS =
	"From Nepal Rastra Bank's table of provisional figures, which can trail the latest filing. NPL is non-performing loans over total loans. CAR, the capital ratio, is total capital fund over risk-weighted assets. The sector medians cover listed lenders at the same quarter. Two published checks read these figures, and both count towards Quality; a lender with an NPL of 5% or more is rated C at best. A figure that meets its rule counts only while it is at most two quarters behind the latest filing.";

export const sectorName = (sector: Sector) => sectorNames[sector] ?? 'Others';
export const companyUrl = (symbol: string) => `${SITE_URL}/company/${encodeURIComponent(symbol)}`;

// Everything both formats print. The API computed the figures; this only names and dates them.
export function buildCompanyExport(
	company: Company,
	history: Fundamental[], // newest first
	story: GetCompanyStoryResponse,
	screener: ScreenerRow[]
) {
	const filings = new Map(history.map((f) => [f.period, f]));
	const rows = new Map(screener.map((r) => [r.symbol, r]));
	const quote = story.quote;

	const latestQuarter = history.find((f) => f.quarter);
	const dividendYear = story.fiscalYears.find((y) => y.cash !== undefined);
	const ratioOrigin = (ratio: string) => {
		if (ratio === 'yield')
			return { period: dividendYear && `FY ${dividendYear.year}`, source: dividendYear?.source };
		return {
			// Only the screener row says whether the PE is priced on four quarters or on one.
			period: ratio === 'pe' ? rows.get(company.symbol)?.period : latestQuarter?.period,
			source: latestQuarter?.sourceUrl
		};
	};

	// Peers arrive in PE order; hydropower has over a hundred, so keep the nearest each way.
	const mine = Math.max(
		0,
		story.peers.findIndex((p) => p.symbol === company.symbol)
	);
	const nearest = story.peers
		.slice(Math.max(0, mine - PEERS_EACH_SIDE), mine + PEERS_EACH_SIDE + 1)
		.filter((p) => p.symbol !== company.symbol);

	return {
		symbol: company.symbol,
		name: company.name,
		exchange: 'Nepal Stock Exchange (NEPSE)',
		sector: sectorName(company.sector),
		listing_status: company.status ? CompanyStatus[company.status].toLowerCase() : MISSING,
		page_url: companyUrl(company.symbol),
		notice: NOTICE,
		close: quote
			? {
					price_rs: quote.close,
					change_rs: quote.change ?? null,
					change_percent: quote.changePercent ?? null,
					date: quote.businessDate,
					date_bikram_sambat: recorded(quote.businessDateBs),
					source_url: MISSING
				}
			: null,
		rating: story.rating
			? {
					letter: story.rating.letter || null,
					checks_holding: story.rating.holds,
					checks_evaluated: story.rating.evaluated,
					checks_total: story.rating.total,
					coverage: story.rating.coverage || null,
					cap_reason: story.rating.capReason || null,
					not_enough_data_reason: story.rating.reason || null,
					scale: story.rating.scale || null
				}
			: null,
		price_label: story.price?.label || null,
		price_text: story.price?.text || null,
		claims: story.claims.map((c) => ({
			kind: c.kind,
			text: c.text,
			value: c.value,
			unit: c.unit || null,
			period: recorded(c.period),
			source_url: recorded(c.source)
		})),
		ratios: story.strips.map((s) => {
			const origin = ratioOrigin(s.ratio);
			return {
				name: RATIOS[s.ratio]?.name ?? s.ratio,
				unit: RATIOS[s.ratio]?.unit ?? null,
				value: s.value ?? null,
				period: recorded(origin.period),
				source_url: recorded(origin.source),
				basis: recorded(RATIOS[s.ratio]?.basis),
				sector_median: s.sector?.median ?? null,
				sector_median_company_count: s.sector?.count ?? null,
				sector_median_period: "each company's latest filed quarter",
				sector_median_source_url: MISSING,
				own_three_year_median: s.own?.median ?? null
			};
		}),
		// Undefined for a company that does not lend, which leaves the key out of the JSON.
		lender_health: isLender(company.sector) ? lenderHealth(story.lenderHealth) : undefined,
		checks: story.checks.map(({ name, rule, verdict, axis, finding, counts }) => ({
			name,
			rule,
			verdict,
			axis,
			counts_towards_quality: counts,
			finding: finding || null
		})),
		fiscal_years: story.fiscalYears.map((y) => {
			// The engine takes the annual filing and falls back to Q4, so its source follows that order.
			const filing = filings.get(`FY ${y.year}`) ?? filings.get(`Q4 ${y.year}`);
			return {
				fiscal_year: y.year,
				eps_rs: y.eps ?? null,
				net_profit_rs: y.profit ?? null,
				book_value_per_share_rs: y.bookValue ?? null,
				results_published_date: recorded(filing?.publishedAt),
				results_source_url: recorded(filing?.sourceUrl),
				payout_status: y.payout,
				bonus_percent_of_par: y.bonus ?? null,
				cash_percent_of_par: y.cash ?? null,
				rights_percent_of_par: y.rights ?? null,
				payout_source_url: recorded(y.source),
				bonus_adjusted_return_percent: y.return ?? null
			};
		}),
		recent_quarters: story.quarters
			.slice(-RECENT_QUARTERS)
			.reverse()
			.map((q) => ({
				period: q.period,
				quarter_only_net_profit_rs: q.profit,
				quarter_only_eps_rs: q.eps ?? null,
				annualized_eps_as_filed_rs: q.annualizedEps ?? null,
				annualized_eps_overstates_year: q.isMonsoon && (q.annualizedEps ?? 0) > 0,
				published_date: recorded(q.publishedAt),
				source_url: recorded(q.sourceUrl)
			})),
		ownership: story.ownership.toReversed().map((o) => ({
			as_of_date: o.asOf,
			promoter_percent: o.promoter ?? null,
			public_percent: o.public ?? null,
			source_url: MISSING
		})),
		peers: {
			selection: 'Same-sector companies nearest by PE (no PE when EPS is not positive)',
			sector_company_count: story.peers.length,
			all_companies_url: `${SITE_URL}/screener.json`,
			companies: nearest.map((p) => ({
				symbol: p.symbol,
				name: p.name,
				pe: p.pe ?? null,
				pb: p.pb ?? null,
				period: recorded(rows.get(p.symbol)?.period),
				close_date: recorded(rows.get(p.symbol)?.closeDate),
				source_url: `${companyUrl(p.symbol)}.json`
			}))
		},
		data_dates: {
			close_date: recorded(quote?.businessDate),
			prices_synced_at_utc: recorded(story.syncedAt),
			newest_filing_period: recorded(story.lastFiling),
			newest_filing_date: recorded(story.filedAt),
			newest_filing_date_is: story.filedAtSeen
				? 'the day NTX first stored the filing'
				: 'the day the exchange published the filing'
		}
	};
}

function lenderHealth(h: GetCompanyStoryResponse['lenderHealth']) {
	return {
		period: recorded(h?.period),
		published_date: recorded(h?.publishedDate),
		source_url: recorded(h?.sourceUrl),
		npl_percent: h?.nplPercent ?? null,
		npl_sector_median_percent: h?.nplSector?.median ?? null,
		npl_sector_median_company_count: h?.nplSector?.count ?? null,
		car_percent: h?.carPercent ?? null,
		car_sector_median_percent: h?.carSector?.median ?? null,
		car_sector_median_company_count: h?.carSector?.count ?? null,
		basis: LENDER_BASIS
	};
}

export type CompanyExport = ReturnType<typeof buildCompanyExport>;

// The API sends unrounded float64; four decimals keeps small ratios readable.
export const toJson = (data: unknown) =>
	JSON.stringify(data, (_, v) => (typeof v === 'number' ? Math.round(v * 1e4) / 1e4 : v));

const num = (v: number | null) =>
	v === null ? MISSING : v.toLocaleString('en-US', { maximumFractionDigits: 2 });
export const withUnit = (v: number | null, unit: string | null) => {
	if (v === null) return MISSING;
	return unit === 'Rs' ? `Rs ${num(v)}` : `${num(v)}${unit ?? ''}`;
};
const link = (url: string) => (url === MISSING ? MISSING : `<${url}>`);

function table(head: string[], rows: (string | number)[][]): string {
	if (rows.length === 0) return 'None recorded.';
	const line = (cells: (string | number)[]) =>
		`| ${cells.map((c) => String(c).replaceAll('|', '\\|')).join(' | ')} |`;
	return [line(head), line(head.map(() => '---')), ...rows.map(line)].join('\n');
}

function lenderSection(h: CompanyExport['lender_health']): string {
	if (!h) return '';
	const row = (name: string, value: number | null, median: number | null, count: number | null) => [
		name,
		withUnit(value, '%'),
		h.period,
		withUnit(median, '%'),
		count ?? MISSING,
		h.published_date,
		link(h.source_url)
	];
	return `## Lender health

${table(
	['Figure', 'Value', 'Period', 'Sector median', 'Companies in median', 'Published', 'Source'],
	[
		row('NPL', h.npl_percent, h.npl_sector_median_percent, h.npl_sector_median_company_count),
		row(
			'Capital ratio (CAR)',
			h.car_percent,
			h.car_sector_median_percent,
			h.car_sector_median_company_count
		)
	]
)}

${h.basis}

`;
}

export function toMarkdown(d: CompanyExport): string {
	const { close, rating, data_dates: dates } = d;
	const quality =
		rating &&
		[
			`${qualityText(rating.letter ?? '', rating.not_enough_data_reason ?? '')}${rating.coverage ? `, ${rating.coverage}` : ''}.`,
			rating.cap_reason,
			rating.not_enough_data_reason,
			'A summary of the checks below that count towards Quality, not a recommendation.'
		]
			.filter(Boolean)
			.join(' ');
	const price = [d.price_label && `${d.price_label}.`, d.price_text].filter(Boolean).join(' ');
	return `# ${d.name} (${d.symbol})

${d.notice}

- Exchange: ${d.exchange}
- Sector: ${d.sector}
- Listing status: ${d.listing_status}
- Page: ${d.page_url}
- Close: ${
		close
			? `Rs ${num(close.price_rs)} on ${close.date} (${close.date_bikram_sambat} BS), change ${withUnit(close.change_percent, '%')} on the previous close, source URL ${MISSING}`
			: MISSING
	}
- Quality: ${quality ?? MISSING}
- Price against the sector and its own past: ${price || MISSING}

## What the filings say

${d.claims.map((c) => `- ${c.text} Period: ${c.period}. Source: ${link(c.source_url)}`).join('\n') || 'None recorded.'}

## Ratios against the sector

${table(
	[
		'Ratio',
		'Value',
		'Period',
		'Sector median',
		'Companies in median',
		'Own 3-year median',
		'Source'
	],
	d.ratios.map((r) => [
		r.name,
		withUnit(r.value, r.unit),
		r.period,
		withUnit(r.sector_median, r.unit),
		r.sector_median_company_count ?? MISSING,
		withUnit(r.own_three_year_median, r.unit),
		link(r.source_url)
	])
)}

${d.ratios.map((r) => `- ${r.name}: ${r.basis}`).join('\n')}
- Sector medians are over each company's latest filed quarter; source URL ${MISSING}.

${lenderSection(d.lender_health)}## Checks

${table(
	['Check', 'Verdict', 'Counts towards Quality', 'Finding', 'Rule'],
	d.checks.map((c) => [
		c.name,
		c.verdict,
		c.counts_towards_quality ? 'yes' : 'no',
		c.finding ?? '—',
		c.rule
	])
)}${rating?.scale ? `\n\n${rating.scale}` : ''}

## Fiscal years

Payouts are percentages of par value.

${table(
	[
		'Fiscal year',
		'EPS',
		'Net profit',
		'Book value per share',
		'Results source',
		'Payout',
		'Cash',
		'Bonus',
		'Rights',
		'Payout source',
		'Bonus-adjusted return'
	],
	d.fiscal_years.map((y) => [
		y.fiscal_year,
		withUnit(y.eps_rs, 'Rs'),
		withUnit(y.net_profit_rs, 'Rs'),
		withUnit(y.book_value_per_share_rs, 'Rs'),
		link(y.results_source_url),
		y.payout_status,
		withUnit(y.cash_percent_of_par, '%'),
		withUnit(y.bonus_percent_of_par, '%'),
		withUnit(y.rights_percent_of_par, '%'),
		link(y.payout_source_url),
		withUnit(y.bonus_adjusted_return_percent, '%')
	])
)}

## Recent quarters

Profit and EPS are for the quarter alone. Annualized EPS is as filed.

${table(
	['Period', 'Net profit', 'EPS', 'Annualized EPS', 'Published', 'Source'],
	d.recent_quarters.map((q) => [
		q.period,
		withUnit(q.quarter_only_net_profit_rs, 'Rs'),
		withUnit(q.quarter_only_eps_rs, 'Rs'),
		withUnit(q.annualized_eps_as_filed_rs, 'Rs') +
			(q.annualized_eps_overstates_year ? ' (monsoon quarter, overstates the year)' : ''),
		q.published_date,
		link(q.source_url)
	])
)}

## Ownership

${table(
	['As of', 'Promoter', 'Public', 'Source'],
	d.ownership.map((o) => [
		o.as_of_date,
		withUnit(o.promoter_percent, '%'),
		withUnit(o.public_percent, '%'),
		link(o.source_url)
	])
)}

## Peers

${d.peers.selection}, out of ${d.peers.sector_company_count} in the sector. All listed companies: ${d.peers.all_companies_url}

${table(
	['Symbol', 'Name', 'PE', 'PB', 'Period', 'Close date', 'Source'],
	d.peers.companies.map((p) => [
		p.symbol,
		p.name,
		withUnit(p.pe, 'x'),
		withUnit(p.pb, 'x'),
		p.period,
		p.close_date,
		link(p.source_url)
	])
)}

## Data dates

- Close: ${dates.close_date}
- Prices synced (UTC): ${dates.prices_synced_at_utc}
- Newest filing: ${dates.newest_filing_period}, ${dates.newest_filing_date} (${dates.newest_filing_date_is})
`;
}

// Markup in <head>; a company name is exchange data, so "<" must not be able to end the script.
export function companyJsonLd(company: Company): string {
	return JSON.stringify({
		'@context': 'https://schema.org',
		'@type': 'Corporation',
		name: company.name,
		// schema.org asks for the ISO 10383 market code before the ticker; NEPSE is XNEP.
		tickerSymbol: `XNEP ${company.symbol}`,
		// Corporation has no exchange property, so the exchange is named on the identifier.
		identifier: {
			'@type': 'PropertyValue',
			propertyID: 'Nepal Stock Exchange (NEPSE) symbol',
			value: company.symbol
		},
		url: companyUrl(company.symbol)
	}).replaceAll('<', '\\u003c');
}
