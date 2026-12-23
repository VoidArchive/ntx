import { PlantState } from '#lib/gen/ntx/v1/hydro_pb.js';

// Quiet grey-blue: on most days every mark on the map has this colour, so it must not alarm.
const CALM = 'light-dark(oklch(0.49 0.05 245), oklch(0.66 0.05 240))';
// The page's amber and red are too pale for a small mark on a light chip (4.5:1).
const AMBER = 'light-dark(oklch(0.49 0.11 70), var(--color-caution))';
const RED = 'light-dark(oklch(0.5 0.18 25), var(--color-negative))';

// A state is carried by a glyph and a label as well as a colour, in rows and in the legend.
export const STATE: Record<
	PlantState,
	{ key: string; label: string; glyph: string; color: string }
> = {
	[PlantState.UNSPECIFIED]: {
		key: 'unknown',
		label: 'unknown',
		glyph: '◉',
		color: 'var(--color-muted-foreground)'
	},
	[PlantState.NORMAL]: {
		key: 'normal',
		label: 'normal',
		glyph: '●',
		color: CALM
	},
	[PlantState.HEAVY_RAIN]: {
		key: 'heavy_rain',
		label: 'heavy rain',
		glyph: '△',
		color: AMBER
	},
	[PlantState.HIGH_DISCHARGE]: {
		key: 'high_discharge',
		label: 'high discharge',
		glyph: '▲',
		color: RED
	}
};

// In order of severity, then UNSPECIFIED: a figure is missing or not usable.
export const STATES = [
	PlantState.NORMAL,
	PlantState.HEAVY_RAIN,
	PlantState.HIGH_DISCHARGE,
	PlantState.UNSPECIFIED
];

export function stateFromKey(key: string): PlantState | undefined {
	const hit = Object.entries(STATE).find(([, s]) => s.key === key && key !== '');
	return hit ? (Number(hit[0]) as PlantState) : undefined;
}

export function num(value: number | undefined, digits = 1): string {
	if (value === undefined) return 'not recorded';
	return value.toLocaleString('en-NP', {
		minimumFractionDigits: digits,
		maximumFractionDigits: digits
	});
}

export const rain = (mm: number | undefined) =>
	mm === undefined ? 'rain not recorded' : `${num(mm)} mm`;

// A plant's PE, or why there is none; a period without one means the company made no profit.
export function peText(p: { pe?: number; close?: number; period: string }): string {
	if (p.pe !== undefined) return `${num(p.pe)}x`;
	return p.period && p.close !== undefined ? 'none, no profit' : 'not recorded';
}

// Every discharge figure says it is modelled, and a plant the grid misses says why it has none.
export function discharge(p: { dischargeNote: string }, m3s: number | undefined): string {
	if (p.dischargeNote) return `discharge ${p.dischargeNote}`;
	return m3s === undefined ? 'discharge not recorded' : `${num(m3s)} m³/s modelled`;
}

// "2026-12-23" as "23 Dec 2026"
export const dayText = (iso: string) =>
	new Date(iso).toLocaleDateString('en-GB', {
		day: 'numeric',
		month: 'short',
		year: 'numeric',
		timeZone: 'UTC'
	});

export const STATUS_LABEL: Record<string, string> = {
	operating: 'operating',
	under_construction: 'under construction'
};
