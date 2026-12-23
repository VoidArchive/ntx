import { Code, ConnectError } from '@connectrpc/connect';
import { apiBaseUrl, createApiClient } from '#lib/api/client.js';
import {
	buildCompanyExport,
	companyUrl,
	toJson,
	toMarkdown,
	type CompanyExport
} from '#lib/company-export.js';
import navData from '#lib/data/nav.json';
import { findCompanyInFunds, summarizeFunds } from '#lib/fund-holdings.js';
import type { Fund } from '#lib/types/fund.js';
import { SITE_URL } from '#lib/utils.js';

export const PUBLIC_JSON = {
	'Content-Type': 'application/json; charset=utf-8',
	'Access-Control-Allow-Origin': '*'
};
export const SHORT_CACHE = { 'Cache-Control': 'public, max-age=300' };

const SYMBOLS_URL = `${SITE_URL}/screener.json`;

const FORMATS = {
	json: {
		headers: PUBLIC_JSON,
		body: toJson,
		failure: (message: string) => toJson({ error: message, find_symbols_at: SYMBOLS_URL })
	},
	md: {
		headers: { 'Content-Type': 'text/markdown; charset=utf-8' },
		body: toMarkdown,
		failure: (message: string) => `${message} Symbols by company name: ${SYMBOLS_URL}\n`
	}
} satisfies Record<
	string,
	{
		headers: Record<string, string>;
		body: (data: CompanyExport) => string;
		failure: (message: string) => string;
	}
>;

// Built without cookies: the public endpoints must never carry the owner's thesis.
async function loadCompany(symbol: string): Promise<CompanyExport | undefined> {
	const { company: companies, story: stories } = createApiClient(apiBaseUrl());
	const [{ company }, { history }, { rows }] = await Promise.all([
		companies.getCompany({ symbol }),
		companies.getFundamentals({ symbol }),
		// Only dates the ratios; without it those periods read "not recorded".
		companies.listScreener({}).catch(() => ({ rows: [] }))
	]);
	if (!company) return undefined;
	const funds = navData as Fund[];
	const story = await stories.getCompanyStory({
		symbol,
		funds: summarizeFunds(funds, findCompanyInFunds(funds, company.name))
	});
	return buildCompanyExport(company, history, story, rows);
}

export async function companyResponse(param: string, url: URL, format: keyof typeof FORMATS) {
	const { headers, body, failure } = FORMATS[format];
	const symbol = param.toUpperCase();
	if (param !== symbol) {
		const location = `${new URL(companyUrl(symbol)).pathname}.${format}${url.search}`;
		return new Response(null, { status: 301, headers: { ...headers, Location: location } });
	}
	let data: CompanyExport | undefined;
	try {
		data = await loadCompany(symbol);
	} catch (e) {
		if (!(e instanceof ConnectError && e.code === Code.NotFound)) {
			console.error(e);
			return new Response(failure('The NTX database did not answer. Try again in a minute.'), {
				status: 502,
				headers: { ...headers, 'Cache-Control': 'no-store' }
			});
		}
	}
	if (!data)
		return new Response(failure(`No company with the symbol ${symbol}.`), {
			status: 404,
			headers: { ...headers, ...SHORT_CACHE }
		});
	return new Response(body(data), { headers: { ...headers, ...SHORT_CACHE } });
}
