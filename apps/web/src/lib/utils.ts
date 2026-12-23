import { clsx, type ClassValue } from 'clsx';
import { twMerge } from 'tailwind-merge';
import { Sector } from '#lib/gen/ntx/v1/common_pb.js';

export function cn(...inputs: ClassValue[]) {
	return twMerge(clsx(inputs));
}

export const SITE_URL = 'https://ntx.anishshrestha.com';

export const sectorNames: Record<number, string> = {
	[Sector.COMMERCIAL_BANK]: 'Commercial Banks',
	[Sector.DEVELOPMENT_BANK]: 'Development Banks',
	[Sector.FINANCE]: 'Finance',
	[Sector.MICROFINANCE]: 'Microfinance',
	[Sector.LIFE_INSURANCE]: 'Life Insurance',
	[Sector.NON_LIFE_INSURANCE]: 'Non-Life Insurance',
	[Sector.HYDROPOWER]: 'Hydropower',
	[Sector.MANUFACTURING]: 'Manufacturing',
	[Sector.HOTEL]: 'Hotels & Tourism',
	[Sector.TRADING]: 'Trading',
	[Sector.INVESTMENT]: 'Investment',
	[Sector.MUTUAL_FUND]: 'Mutual Fund',
	[Sector.OTHERS]: 'Others'
};

// "NABIL, GBIME" lists exactly those companies, and so does "nabil gbime" when every word is a
// symbol. A comma search that names no known symbol, or a search that a company's own name
// contains, stays a plain search and returns nothing here.
export function symbolList(
	query: string,
	companies: { symbol: string; name: string }[]
): { found: string[]; unknown: string[] } | undefined {
	const needle = query.trim().toLowerCase();
	if (!/[\s,]/.test(needle)) return undefined;
	if (companies.some((c) => c.name.toLowerCase().includes(needle))) return undefined;
	const known = new Set(companies.map((c) => c.symbol));
	const asked = [
		...new Set(
			query
				.toUpperCase()
				.split(/[\s,]+/)
				.filter(Boolean)
		)
	];
	const found = asked.filter((s) => known.has(s));
	const unknown = asked.filter((s) => !known.has(s));
	if (!found.length || (unknown.length && !query.includes(','))) return undefined;
	return { found, unknown };
}

// The four sectors Nepal Rastra Bank licenses to lend (GLOSSARY: Lender).
export const isLender = (sector: Sector) =>
	[Sector.COMMERCIAL_BANK, Sector.DEVELOPMENT_BANK, Sector.FINANCE, Sector.MICROFINANCE].includes(
		sector
	);

// Large rupee amounts and counts in arba, crore and lakh.
export function formatLarge(value: number, digits = 2): string {
	const size = Math.abs(value); // a loss takes the same unit as a profit
	if (size >= 1_000_000_000) return `${(value / 1_000_000_000).toFixed(digits)} Arba`;
	if (size >= 10_000_000) return `${(value / 10_000_000).toFixed(digits)} Cr`;
	if (size >= 100_000) return `${(value / 100_000).toFixed(digits)} L`;
	return value.toLocaleString('en-NP');
}

// A market cap or a turnover in crore, the unit NEPSE readers compare in.
export function crore(value: number, digits = 0): string {
	const amount = (value / 1e7).toLocaleString('en-NP', {
		minimumFractionDigits: digits,
		maximumFractionDigits: digits
	});
	return `Rs ${amount} crore`;
}

const DAY_MS = 86_400_000;

// Prices oldest first from the last `days` calendar days before the newest one; 0 keeps them all.
// At least two, so a short range after a market closure still draws a line.
export function pricesWithin<T extends { businessDate: string }>(prices: T[], days: number): T[] {
	const sorted = [...prices].sort((a, b) => a.businessDate.localeCompare(b.businessDate));
	if (days === 0 || sorted.length === 0) return sorted;
	const since = Date.parse(sorted[sorted.length - 1].businessDate) - days * DAY_MS;
	const first = sorted.findIndex((p) => Date.parse(p.businessDate) >= since);
	return sorted.slice(Math.max(0, Math.min(first, sorted.length - 2)));
}

// Change over the last year of closes; undefined when the history does not reach back that far.
// 350 days, because the Dashain break can leave the first close of the year two weeks late.
export function yearChange(prices: { businessDate: string; close?: number; ltp?: number }[]) {
	const closes = pricesWithin(prices, 365)
		.map((p) => ({ date: p.businessDate, value: p.close ?? p.ltp ?? 0 }))
		.filter((c) => c.value > 0);
	const first = closes[0];
	const last = closes[closes.length - 1];
	if (!first || Date.parse(last.date) - Date.parse(first.date) < 350 * DAY_MS) return undefined;
	return { percent: (last.value / first.value - 1) * 100, from: first.date, to: last.date };
}

// Position on a strip, 0 to 100, with the median pinned at 50: the half below the median fills
// the left half and the half above fills the right, so one outlier cannot crush the rest against
// an end and "left of centre" always reads as below the median.
export function at(range: { low: number; median: number; high: number }, value: number): number {
	if (value <= range.median) {
		const span = range.median - range.low;
		return span <= 0 ? 50 : Math.max(0, (50 * (value - range.low)) / span);
	}
	const span = range.high - range.median;
	return span <= 0 ? 50 : Math.min(100, 50 + (50 * (value - range.median)) / span);
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export type WithoutChild<T> = T extends { child?: any } ? Omit<T, 'child'> : T;
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export type WithoutChildren<T> = T extends { children?: any } ? Omit<T, 'children'> : T;
export type WithoutChildrenOrChild<T> = WithoutChildren<WithoutChild<T>>;
export type WithElementRef<T, U extends HTMLElement = HTMLElement> = T & { ref?: U | null };
