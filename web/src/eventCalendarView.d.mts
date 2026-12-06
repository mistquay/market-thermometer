import type { CalendarEvent, EventSyncReport } from './api'
export const EVENT_TYPE_LABELS: Record<string, string>
export const SYNC_SCOPES: { value: 'watchlist' | 'market'; label: string }[]
export function eventTypeLabel(item: CalendarEvent | null | undefined): string
export function eventFilterKey(item: CalendarEvent | null | undefined): string
export function eventTypeOptions(items: CalendarEvent[] | null | undefined): { value: string; label: string }[]
export function filterEvents(items: CalendarEvent[] | null | undefined, filter: string): CalendarEvent[]
export function sortEvents(items: CalendarEvent[] | null | undefined): CalendarEvent[]
export function syncSummary(report: EventSyncReport | null | undefined): string
