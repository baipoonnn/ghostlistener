// Intl.DurationFormat is Baseline 2025; fall back to plain numbers on older browsers.
const hasDurationFormat = typeof Intl !== 'undefined' && 'DurationFormat' in Intl;

/** 3:12 style countdown. */
export function countdown(totalSeconds: number): string {
	const s = Math.max(0, Math.round(totalSeconds));
	const parts = { hours: Math.floor(s / 3600), minutes: Math.floor((s % 3600) / 60), seconds: s % 60 };
	if (hasDurationFormat) {
		return new Intl.DurationFormat(undefined, { style: 'digital', hoursDisplay: 'auto' }).format(parts);
	}
	const mm = String(parts.minutes).padStart(parts.hours ? 2 : 1, '0');
	return `${parts.hours ? parts.hours + ':' : ''}${mm}:${String(parts.seconds).padStart(2, '0')}`;
}

/** "12 hr, 5 min" style listening time. */
export function listened(ms: number): string {
	const minutes = Math.round(ms / 60_000);
	const parts = { hours: Math.floor(minutes / 60), minutes: minutes % 60 };
	if (hasDurationFormat) {
		return new Intl.DurationFormat(undefined, { style: 'short' }).format(parts) || '0 min';
	}
	return parts.hours ? `${parts.hours} h ${parts.minutes} min` : `${parts.minutes} min`;
}
