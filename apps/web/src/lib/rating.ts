import type { ScreenerRow } from '#lib/gen/ntx/v1/company_pb.js';

const NOT_ENOUGH_DATA = 'Not enough data';
export const NO_LETTER = 'none'; // the ?rating= value that picks the companies without a letter

export const LETTERS = ['A', 'B', 'C', 'D'];
export const PRICE_LABELS = ['low', 'fair', 'high'];

// The Quality letter or the words that stand in its place. Without a reason nothing was
// worked out, which is a gap in the record and not a finding about the company.
export const qualityText = (letter: string, reason: string) =>
	letter || (reason ? NOT_ENOUGH_DATA : 'not recorded');

// Whether a row passes the screener's Quality and price filters; '' lets every row through.
export function passes(r: ScreenerRow, quality: string, price: string): boolean {
	if (price && r.priceLabel !== price) return false;
	if (quality === NO_LETTER) return !r.rating && !!r.ratingReason;
	return !quality || r.rating === quality;
}

const place = (order: string[], value: string) =>
	order.includes(value) ? order.indexOf(value) : undefined;

// What the three readings sort by; undefined, which sorts last, when there is none.
export const readingOrder = {
	rating: (r: ScreenerRow) => place(LETTERS, r.rating),
	price: (r: ScreenerRow) => place(PRICE_LABELS, r.priceLabel),
	checked: (r: ScreenerRow) => (r.ratingTotal ? r.ratingEvaluated / r.ratingTotal : undefined)
};

// Why a row has no letter or no price label, in the API's sentences; '' when it has both.
export const missingReasons = (r: ScreenerRow) =>
	[r.ratingReason, r.priceLabel ? '' : r.priceText].filter(Boolean).join(' ');
