import type { Fund } from '#lib/types/fund.js';
import { error, redirect } from '@sveltejs/kit';
import navData from '#lib/data/nav.json';

export async function load({ params, url }) {
	const symbol = params.symbol.toUpperCase();
	if (params.symbol !== symbol)
		redirect(301, `/mutual-funds/${encodeURIComponent(symbol)}${url.search}`);

	const funds: Fund[] = navData as Fund[];

	const fund = funds.find((f) => f.symbol === symbol);

	if (!fund) {
		throw error(404, `No fund has the symbol ${params.symbol}.`);
	}

	return { fund, funds };
}
