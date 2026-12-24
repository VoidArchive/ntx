import { create } from '@bufbuild/protobuf';
import { describe, expect, it } from 'vitest';
import { ScreenerRowSchema } from './gen/ntx/v1/company_pb.js';
import { missingReasons, NO_LETTER, passes, qualityText, readingOrder } from './rating.js';

const row = (init: object) => create(ScreenerRowSchema, init);
const rated = row({
	rating: 'B',
	priceLabel: 'high',
	priceText: 'At Rs 10.',
	ratingEvaluated: 7,
	ratingTotal: 8
});
const reason = 'No quarterly filing is recorded.';
const noLabel = 'No price label: fewer than two comparisons can be made.';
const thin = row({ ratingReason: reason, priceText: noLabel, ratingTotal: 6 });
const notComputed = row({});

describe('qualityText', () => {
	it('tells too little data from a rating that was never worked out', () => {
		expect(qualityText('B', '')).toBe('B');
		expect(qualityText('', reason)).toBe('Not enough data');
		expect(qualityText('', '')).toBe('not recorded');
	});
});

describe('passes', () => {
	const picked = (quality: string, price: string) =>
		[rated, thin, notComputed].map((r) => passes(r, quality, price));

	it('lets every row through without a filter', () => {
		expect(picked('', '')).toEqual([true, true, true]);
	});
	it('matches the exact letter, and "none" only where the reason is known', () => {
		expect(picked('B', '')).toEqual([true, false, false]);
		expect(picked('A', '')).toEqual([false, false, false]);
		expect(picked(NO_LETTER, '')).toEqual([false, true, false]);
	});
	it('needs both filters to match', () => {
		expect(picked('B', 'high')).toEqual([true, false, false]);
		expect(picked('B', 'low')).toEqual([false, false, false]);
	});
});

describe('readingOrder', () => {
	it('orders the readings and leaves a missing one undefined', () => {
		expect(readingOrder.rating(rated)).toBe(1);
		expect(readingOrder.price(rated)).toBe(2);
		expect(readingOrder.checked(rated)).toBe(0.875);
		expect(readingOrder.checked(thin)).toBe(0);
		expect([readingOrder.rating(thin), readingOrder.price(thin)]).toEqual([undefined, undefined]);
		expect(readingOrder.checked(notComputed)).toBeUndefined();
	});
});

it('gives the reasons for what a row lacks, and none for a full one', () => {
	expect(missingReasons(rated)).toBe('');
	expect(missingReasons(thin)).toBe(`${reason} ${noLabel}`);
});
