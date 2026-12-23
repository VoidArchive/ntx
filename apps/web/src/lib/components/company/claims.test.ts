import { create } from '@bufbuild/protobuf';
import { describe, expect, it } from 'vitest';
import { CheckSchema, ClaimSchema } from '#lib/gen/ntx/v1/story_pb.js';
import { unrepeated } from './claims.js';

const claims = (...texts: string[]) => texts.map((text) => create(ClaimSchema, { text }));
const checks = (finding: string) => [create(CheckSchema, { finding })];
const left = (texts: string[], finding: string) =>
	unrepeated(claims(...texts), checks(finding)).map((c) => c.text);

describe('unrepeated', () => {
	const paid = 'For FY 2082/83 the company paid 6% cash.';
	const share = 'The cash dividend was 36.73% of FY 2082/83 profit.';

	it('leaves out a sentence whose figures a finding states', () => {
		const finding = 'The cash dividend was 36.73% of FY 2082/83 profit, above the 30% line.';
		expect(left([paid, share], finding)).toEqual([paid]);
	});

	it('keeps a sentence with a figure of its own, and all of them without a finding', () => {
		expect(left([paid, share], 'The cash dividend was 36.70% of profit.')).toEqual([paid, share]);
		expect(left([paid, share], '')).toEqual([paid, share]);
	});

	it('keeps the first sentence and one without figures', () => {
		const first = 'Net profit for Q1 2083/84 was Rs 67.14 crore.';
		const best = 'Best Q1 in five years.';
		const finding = 'Net profit fell to Rs 67.14 crore in Q1 2083/84 from Rs 69.22 crore.';
		expect(left([first, best], finding)).toEqual([first, best]);
	});
});
