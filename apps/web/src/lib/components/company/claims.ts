import type { Check, Claim } from '#lib/gen/ntx/v1/story_pb.js';

const figures = (text: string): string[] => text.match(/\d+\.\d+/g) ?? [];

// Leaves out a sentence whose every figure a finding beside it already states. The first
// sentence stays: it opens the section and the ones after it lean on it.
export function unrepeated(claims: Claim[], checks: Check[]): Claim[] {
	const stated = checks.map((c) => figures(c.finding));
	return claims.filter((c, i) => {
		const own = figures(c.text);
		return i === 0 || !own.length || !stated.some((s) => own.every((f) => s.includes(f)));
	});
}
