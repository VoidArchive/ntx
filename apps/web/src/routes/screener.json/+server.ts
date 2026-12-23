import { apiBaseUrl, createApiClient } from '#lib/api/client.js';
import { NOTICE, companyUrl, sectorName, toJson } from '#lib/company-export.js';
import { PUBLIC_JSON, SHORT_CACHE } from '#lib/server/company-response.js';
import { SITE_URL, isLender } from '#lib/utils.js';
import type { RequestHandler } from './$types';

export const GET: RequestHandler = async () => {
	let rows, ratingScale;
	try {
		({ rows, ratingScale } = await createApiClient(apiBaseUrl()).company.listScreener({}));
	} catch (e) {
		console.error(e);
		return new Response(
			toJson({ error: 'The NTX database did not answer. Try again in a minute.' }),
			{ status: 502, headers: { ...PUBLIC_JSON, 'Cache-Control': 'no-store' } }
		);
	}
	const body = {
		notice: NOTICE,
		page_url: `${SITE_URL}/screener`,
		fields: {
			ratio_period:
				'The filing behind pe, pb, eps_rs and roe_percent. When it starts "4Q to", pe, eps_rs and roe_percent use trailing four-quarter EPS; otherwise the annualized EPS as filed.',
			roe_percent: 'EPS of ratio_period over book value per share in the latest filing.',
			close_date: 'The trading day of close_rs, market_cap_rs and turnover_rs.',
			dividend_yield_percent:
				'Cash dividend over close_rs. Its fiscal year is not recorded here; see company_url. Null when the latest notice gives no figure.',
			lender_metrics_period:
				"The quarter of npl_percent and car_percent, which can trail ratio_period. Both are Nepal Rastra Bank's provisional figures for banks, finance companies and microfinance; the published date and source are in the full record at company_url.",
			npl_percent: 'Non-performing loans over total loans.',
			car_percent: 'Capital ratio: total capital fund over risk-weighted assets.',
			change_percent:
				'close_rs against the previous close. Null when close_date is older than most companies share, or on an ex-date.',
			rating: `Quality, A to D. Null when there is not enough data, which is not a low letter; rating_reason says why. ${ratingScale} Not a recommendation.`,
			rating_reason: 'Why there is no letter. Null with one.',
			rating_coverage: 'How many of the checks that count towards Quality could be judged.',
			rating_cap_reason:
				'Why the letter is lower than the checks alone would give: a high NPL or a loss. Null otherwise.',
			price_label:
				"low, fair or high: PE and PB against the sector's medians and the company's own. Says nothing about Quality and is not a recommendation. Null when it cannot be given.",
			price_text: 'The figures and periods behind price_label, or why there is none.',
			company_url: 'Append .json or .md for the full record with filing URLs.',
			null: 'Not recorded, or not defined, such as pe when EPS is not positive.'
		},
		companies: rows.map((r) => ({
			symbol: r.symbol,
			name: r.name,
			sector: sectorName(r.sector),
			close_rs: r.close ?? null,
			close_date: r.closeDate || 'not recorded',
			change_percent: r.changePercent ?? null,
			pe: r.pe ?? null,
			pb: r.pb ?? null,
			eps_rs: r.eps ?? null,
			roe_percent: r.roe ?? null,
			ratio_period: r.period || 'not recorded',
			dividend_yield_percent: r.yield ?? null,
			npl_percent: r.nplPercent ?? null,
			car_percent: r.carPercent ?? null,
			lender_metrics_period: isLender(r.sector) ? r.lenderMetricsPeriod || 'not recorded' : null,
			market_cap_rs: r.marketCap ?? null,
			turnover_rs: r.turnover ?? null,
			rating: r.rating || null,
			rating_coverage: r.ratingCoverage || null,
			rating_reason: r.ratingReason || null,
			rating_cap_reason: r.ratingCapReason || null,
			price_label: r.priceLabel || null,
			price_text: r.priceText || null,
			company_url: companyUrl(r.symbol)
		}))
	};
	return new Response(toJson(body), { headers: { ...PUBLIC_JSON, ...SHORT_CACHE } });
};
