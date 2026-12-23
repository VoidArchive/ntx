import { createApiClient } from '#lib/api/client.js';
import { askedSymbols, MOST } from '#lib/compare.js';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = async ({ parent, url }) => {
	const asked = askedSymbols(url.searchParams.get('s'));
	if (asked.length === 0) return { companies: [], unknown: [], leftOut: [] };
	const { apiUrl } = await parent();
	const { company, story } = createApiClient(apiUrl);
	const bySymbol = new Map((await company.listScreener({})).rows.map((r) => [r.symbol, r]));
	const rows = asked.flatMap((s) => bySymbol.get(s) ?? []);
	return {
		companies: await Promise.all(
			rows
				.slice(0, MOST)
				.map(async (row) => ({ row, story: await story.getCompanyStory({ symbol: row.symbol }) }))
		),
		unknown: asked.filter((s) => !bySymbol.has(s)),
		leftOut: rows.slice(MOST).map((r) => r.symbol)
	};
};
