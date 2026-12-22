// Intl.DurationFormat is Baseline 2025; fall back to plain numbers on older browsers.
const hasDurationFormat = typeof Intl !== 'undefined' && 'DurationFormat' in Intl;

const numberFmt = new Intl.NumberFormat();
const dateTimeFmt = new Intl.DateTimeFormat(undefined, {
	month: 'short',
	day: 'numeric',
	hour: 'numeric',
	minute: '2-digit'
});
const dayShortFmt = new Intl.DateTimeFormat(undefined, {
	month: 'short',
	day: 'numeric'
});
const monthFmt = new Intl.DateTimeFormat(undefined, { month: 'short' });
const weekdayFmt = new Intl.DateTimeFormat(undefined, { weekday: 'long' });
const weekdayShortFmt = new Intl.DateTimeFormat(undefined, { weekday: 'short' });
const hourFmt = new Intl.DateTimeFormat(undefined, {
	hour: 'numeric'
});
const relativeFmt = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' });

/** Formats whole numbers with locale grouping separators, e.g. "1,240". */
export function formatNumber(n: number): string {
	return numberFmt.format(n);
}

/** Formats a singular or plural noun phrase, e.g. "1 play" or "4 plays". */
export function pluralize(count: number, singular: string, plural = singular + 's'): string {
	return `${formatNumber(count)} ${count === 1 ? singular : plural}`;
}

/** Formats a clock-style countdown as Spotify does: "3:12", "1:04:09". */
export function countdown(totalSeconds: number): string {
	// Intl.DurationFormat's digital style pads minutes ("03:12"), so this stays manual.
	const s = Math.max(0, Math.round(totalSeconds));
	const h = Math.floor(s / 3600);
	const m = Math.floor((s % 3600) / 60);
	const ss = String(s % 60).padStart(2, '0');
	return h ? `${h}:${String(m).padStart(2, '0')}:${ss}` : `${m}:${ss}`;
}

/** Formats track position or duration in milliseconds as "2:45". */
export function trackTime(ms: number): string {
	const totalSeconds = Math.max(0, Math.floor(ms / 1000));
	return countdown(totalSeconds);
}

/** Hours and minutes in the narrowest form, such as "94h 59m", so a stat tile doesn't wrap. */
export function listenedNarrow(ms: number): string {
	const minutes = Math.round(Math.max(0, ms) / 60_000);
	const parts = { hours: Math.floor(minutes / 60), minutes: minutes % 60 };
	if (hasDurationFormat) {
		return new Intl.DurationFormat(undefined, { style: 'narrow' }).format(parts) || '0m';
	}
	return parts.hours ? `${parts.hours}h ${parts.minutes}m` : `${parts.minutes}m`;
}

/** Formats listening time in a compact, readable form such as "12 hr, 5 min" or "45 sec". */
export function listened(ms: number): string {
	if (ms <= 0) return '0 min';
	if (ms < 60_000) {
		const seconds = Math.max(1, Math.round(ms / 1000));
		if (hasDurationFormat) {
			return new Intl.DurationFormat(undefined, { style: 'short' }).format({ seconds });
		}
		return `${seconds} sec`;
	}
	const minutes = Math.round(ms / 60_000);
	const parts = { hours: Math.floor(minutes / 60), minutes: minutes % 60 };
	if (hasDurationFormat) {
		return new Intl.DurationFormat(undefined, { style: 'short' }).format(parts) || '0 min';
	}
	if (parts.hours && parts.minutes) return `${parts.hours} hr, ${parts.minutes} min`;
	if (parts.hours) return `${parts.hours} hr`;
	return `${parts.minutes} min`;
}

/** Formats listening time in full words for clear prose sentences, e.g. "2 hours, 15 minutes". */
export function listenedLong(ms: number): string {
	if (ms <= 0) return '0 minutes';
	if (ms < 60_000) {
		const seconds = Math.max(1, Math.round(ms / 1000));
		if (hasDurationFormat) {
			return new Intl.DurationFormat(undefined, { style: 'long' }).format({ seconds });
		}
		return pluralize(seconds, 'second');
	}
	const minutes = Math.round(ms / 60_000);
	const parts = { hours: Math.floor(minutes / 60), minutes: minutes % 60 };
	if (hasDurationFormat) {
		return new Intl.DurationFormat(undefined, { style: 'long' }).format(parts) || '0 minutes';
	}
	const chunks: string[] = [];
	if (parts.hours) chunks.push(pluralize(parts.hours, 'hour'));
	if (parts.minutes) chunks.push(pluralize(parts.minutes, 'minute'));
	return chunks.join(', ') || '0 minutes';
}

/** Formats an ISO timestamp as a short localized date and time, e.g. "Dec 4, 10:59 AM". */
export function formatDateTime(iso: string): string {
	const ts = Date.parse(iso);
	if (Number.isNaN(ts)) return iso;
	return dateTimeFmt.format(new Date(ts));
}

/** Formats a YYYY-MM-DD date string as "Dec 4". */
export function formatShortDay(ymd: string): string {
	const d = new Date(`${ymd}T00:00:00`);
	if (Number.isNaN(d.getTime())) return ymd;
	return dayShortFmt.format(d);
}

/** Formats the month of a YYYY-MM-DD date string as "Dec". */
export function formatMonth(ymd: string): string {
	return monthFmt.format(new Date(`${ymd}T00:00:00`));
}

/** Formats a weekday (0 is Sunday) in the user's locale, e.g. "Friday" or "Fri". */
export function formatWeekday(day: number, short = false): string {
	const d = new Date(2026, 0, 4 + day); // 4 January 2026 is a Sunday
	return (short ? weekdayShortFmt : weekdayFmt).format(d);
}

/** Formats an hour of day (0-23) in the user's locale, e.g. "2 AM" or "14". */
export function formatHour(hour: number): string {
	const d = new Date(2026, 0, 1, hour, 0, 0);
	return hourFmt.format(d);
}

/** Formats an elapsed time since a past timestamp, e.g. "Just now", "14 seconds ago", "2 hours ago". */
export function timeAgo(iso: string, nowMs = Date.now()): string {
	const ts = Date.parse(iso);
	if (Number.isNaN(ts)) return '';
	const diffSec = Math.max(0, Math.round((nowMs - ts) / 1000));
	if (diffSec < 5) return 'Just now';
	if (diffSec < 60) return relativeFmt.format(-diffSec, 'second');
	const diffMin = Math.round(diffSec / 60);
	if (diffMin < 60) return relativeFmt.format(-diffMin, 'minute');
	const diffHr = Math.round(diffMin / 60);
	if (diffHr < 24) return relativeFmt.format(-diffHr, 'hour');
	const diffDay = Math.round(diffHr / 24);
	return relativeFmt.format(-diffDay, 'day');
}

/** Formats a share percentage as a rounded integer string like "74%". */
export function formatPercent(part: number, total: number): string {
	if (total <= 0) return '0%';
	return `${Math.round((part / total) * 100)}%`;
}
