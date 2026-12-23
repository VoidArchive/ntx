import { expect, test } from 'vitest';
import type { BankFigure } from '#lib/gen/ntx/v1/portfolio_pb.js';
import { bySource } from './gates.js';

test('a lender’s figures share a line only when quarter and source are the same', () => {
	const f = (label: string, value: number, unit: string, period: string, sourceName: string) =>
		({ label, value, unit, period, sourceName, sourceUrl: '' }) as BankFigure;
	const lines = bySource([
		f('NPL', 1.08, '%', 'Q1 2083/84', 'Nepal Rastra Bank'),
		f('CAR', 12.37, '%', 'Q1 2083/84', 'Nepal Rastra Bank'),
		f('Distributable profit', 5e7, 'Rs', 'Q1 2083/84', 'you typed')
	]);
	expect(lines.map((l) => [l.text, l.source])).toEqual([
		['NPL 1.08% · CAR 12.37%', 'Q1 2083/84, Nepal Rastra Bank'],
		['Distributable profit Rs 5.00 crore', 'Q1 2083/84, you typed']
	]);
});
