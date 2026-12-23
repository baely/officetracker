import { AttendanceState } from './states';
import { Connection } from './storage';

// Wire formats returned by the Go server (pkg/model).
interface YearStatePayload {
  data: {
    months: Record<string, { days: Record<string, { state: number; holiday?: string }> }>;
  };
}

interface NotesPayload {
  data: Record<string, { note: string }>;
}

// month (1-12) -> day (1-31) -> state
export type MonthDays = Record<number, AttendanceState>;

// day (1-31) -> name of the public holiday on that day
export type MonthHolidays = Record<number, string>;

// A tracking year of attendance plus the public holidays that fall in it.
export interface YearDetail {
  days: Record<number, MonthDays>;
  holidays: Record<number, MonthHolidays>;
}

// A state or territory whose public holidays the server can prefill.
export interface HolidayRegion {
  // ISO 3166-2 code, e.g. "AU-VIC".
  code: string;
  name: string;
}

export const WEEKDAYS_LOWER = [
  'monday',
  'tuesday',
  'wednesday',
  'thursday',
  'friday',
  'saturday',
  'sunday',
] as const;
export type Weekday = (typeof WEEKDAYS_LOWER)[number];

// A recurring weekly plan: each weekday maps to a base state (0-3).
export type SchedulePreferences = Record<Weekday, AttendanceState>;

export interface LinkedAccount {
  provider: string;
  providerDisplay: string;
  nickname: string;
}

export interface Settings {
  linkedAccounts: LinkedAccount[];
  schedule: SchedulePreferences;
  // Month (1-12) the tracking year starts on (default October = 10).
  trackingYearStartMonth: number;
  // Attendance target percentage (0 = no target set).
  targetPercent: number;
  // Period the target is measured over.
  targetCadence: TargetCadence;
  // Region whose public holidays are prefilled ('' = none).
  holidayRegion: string;
  // Regions the server offers; empty on servers that predate the feature.
  holidayRegions: HolidayRegion[];
}

// Weekly targets run Monday to Sunday.
export type TargetCadence = 'monthly' | 'weekly';

export interface TokenInfo {
  tokenId: number;
  name: string;
  createdAt: string;
}

function emptySchedule(): SchedulePreferences {
  return {
    monday: AttendanceState.Untracked,
    tuesday: AttendanceState.Untracked,
    wednesday: AttendanceState.Untracked,
    thursday: AttendanceState.Untracked,
    friday: AttendanceState.Untracked,
    saturday: AttendanceState.Untracked,
    sunday: AttendanceState.Untracked,
  };
}

export class ApiError extends Error {
  constructor(
    message: string,
    public status?: number,
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

// True when an error means the stored token is no longer valid (expired or
// revoked) — the app should sign out rather than keep retrying.
export function isUnauthorized(e: unknown): boolean {
  return e instanceof ApiError && (e.status === 401 || e.status === 403);
}

function normaliseBase(baseUrl: string): string {
  return baseUrl.replace(/\/+$/, '');
}

// fetch wrapper that turns a network failure into a friendly ApiError.
async function rawFetch(url: string, init?: RequestInit): Promise<Response> {
  try {
    return await fetch(url, init);
  } catch {
    throw new ApiError('Could not reach the server. Check your connection.');
  }
}

// How a server expects clients to authenticate. 'none' means the server serves
// anonymous requests with no token (e.g. a public read-only instance).
export type ServerAuth = 'auth0' | 'none';

export interface ServerMeta {
  // Authentication scheme the server expects.
  auth: ServerAuth;
  // When true the server rejects all writes; the app locks its UI to read-only.
  readOnly: boolean;
}

// Probes a server's capabilities via GET /api/v1/meta. Servers that predate the
// endpoint (or that can't be reached) fall back to the historical default —
// Auth0 sign-in and a writable instance — so existing instances keep working.
export async function fetchServerMeta(baseUrl: string): Promise<ServerMeta> {
  try {
    const res = await rawFetch(`${normaliseBase(baseUrl)}/api/v1/meta`);
    if (!res.ok) return { auth: 'auth0', readOnly: false };
    const body = (await res.json()) as {
      auth?: string;
      // Accept both the Go snake_case wire form and a camelCase fallback.
      read_only?: boolean;
      readOnly?: boolean;
    };
    return {
      auth: body.auth === 'none' ? 'none' : 'auth0',
      readOnly: !!(body.read_only ?? body.readOnly),
    };
  } catch {
    return { auth: 'auth0', readOnly: false };
  }
}

// Exchanges an Auth0 ID token (obtained natively via react-native-auth0) for a
// long-lived Office Tracker API token. See the server's /auth/native handler.
export async function exchangeNativeToken(
  baseUrl: string,
  idToken: string,
): Promise<string> {
  const res = await rawFetch(`${normaliseBase(baseUrl)}/auth/native`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ id_token: idToken }),
  });
  if (res.status === 401 || res.status === 403) {
    throw new ApiError('Sign in was rejected by the server.', res.status);
  }
  if (!res.ok) {
    throw new ApiError(`Sign in failed (server returned ${res.status}).`, res.status);
  }
  const body = (await res.json()) as { token?: string };
  if (!body.token) {
    throw new ApiError('Server did not return a token.');
  }
  return body.token;
}

export class Api {
  // onUnauthorized fires on a 401/403 so the app can sign out.
  constructor(
    private conn: Connection,
    private onUnauthorized?: () => void,
  ) {}

  private headers(json = false): Record<string, string> {
    const h: Record<string, string> = {};
    if (json) h['Content-Type'] = 'application/json';
    if (this.conn.token) h['Authorization'] = `Bearer ${this.conn.token}`;
    return h;
  }

  private url(path: string): string {
    return `${normaliseBase(this.conn.baseUrl)}${path}`;
  }

  private async request(path: string, init?: RequestInit): Promise<Response> {
    // Defence in depth: the UI hides writes on a read-only server, but never let
    // a mutating request leave the device regardless of which code path calls in.
    const method = (init?.method ?? 'GET').toUpperCase();
    if (this.conn.readOnly && method !== 'GET') {
      throw new ApiError('This server is read-only.', 405);
    }
    const res = await rawFetch(this.url(path), init);
    if (res.status === 401 || res.status === 403) {
      // Token expired or revoked — trigger a sign-out.
      this.onUnauthorized?.();
      throw new ApiError('Your session has expired. Please sign in again.', res.status);
    }
    if (!res.ok) {
      throw new ApiError(`Server returned ${res.status}.`, res.status);
    }
    return res;
  }

  // Verifies the URL is an Office Tracker server. Does not require auth.
  async health(): Promise<void> {
    await this.request('/api/v1/health/check');
  }

  // A tracking year of attendance (scheduled days merged in by the server),
  // flattened to month -> day -> state.
  async getYear(fiscalYear: number): Promise<Record<number, MonthDays>> {
    return (await this.getYearDetail(fiscalYear)).days;
  }

  // getYear plus the names of the public holidays in the user's holiday
  // region, keyed month -> day. Holidays with nothing recorded on them arrive
  // as scheduled "other".
  async getYearDetail(fiscalYear: number): Promise<YearDetail> {
    const res = await this.request(`/api/v1/state/${fiscalYear}`, {
      headers: this.headers(),
    });
    const payload = (await res.json()) as YearStatePayload;
    const out: YearDetail = { days: {}, holidays: {} };
    const months = payload?.data?.months ?? {};
    for (const [monthStr, monthVal] of Object.entries(months)) {
      const month = Number(monthStr);
      const days: MonthDays = {};
      const holidays: MonthHolidays = {};
      for (const [dayStr, dayVal] of Object.entries(monthVal.days ?? {})) {
        days[Number(dayStr)] = dayVal.state as AttendanceState;
        if (dayVal.holiday) holidays[Number(dayStr)] = dayVal.holiday;
      }
      out.days[month] = days;
      out.holidays[month] = holidays;
    }
    return out;
  }

  // Saves a single day. year/month/day are calendar values (not fiscal).
  async putDay(
    year: number,
    month: number,
    day: number,
    state: AttendanceState,
  ): Promise<void> {
    await this.request(`/api/v1/state/${year}/${month}/${day}`, {
      method: 'PUT',
      headers: this.headers(true),
      body: JSON.stringify({ data: { state } }),
    });
  }

  async getNotes(fiscalYear: number): Promise<Record<number, string>> {
    const res = await this.request(`/api/v1/note/${fiscalYear}`, {
      headers: this.headers(),
    });
    const payload = (await res.json()) as NotesPayload;
    const out: Record<number, string> = {};
    for (const [monthStr, val] of Object.entries(payload?.data ?? {})) {
      out[Number(monthStr)] = val.note ?? '';
    }
    return out;
  }

  async putNote(year: number, month: number, note: string): Promise<void> {
    await this.request(`/api/v1/note/${year}/${month}`, {
      method: 'PUT',
      headers: this.headers(true),
      body: JSON.stringify({ data: { note } }),
    });
  }

  // ---- Settings: linked accounts + recurring schedule ----

  async getSettings(): Promise<Settings> {
    const res = await this.request('/api/v1/settings/', {
      headers: this.headers(),
    });
    const p = (await res.json()) as {
      linked_accounts?: { provider: string; provider_display: string; nickname: string }[];
      schedule_preferences?: Partial<Record<Weekday, number>>;
      calendar_preferences?: { tracking_year_start_month?: number };
      target_preferences?: { target_percent?: number; target_cadence?: string };
      holiday_preferences?: { region?: string };
      holiday_regions?: HolidayRegion[];
    };
    const sp = p.schedule_preferences ?? {};
    const schedule = emptySchedule();
    for (const day of WEEKDAYS_LOWER) {
      schedule[day] = (sp[day] ?? 0) as AttendanceState;
    }
    const linkedAccounts = (p.linked_accounts ?? []).map((a) => ({
      provider: a.provider,
      providerDisplay: a.provider_display,
      nickname: a.nickname,
    }));
    const startMonth = p.calendar_preferences?.tracking_year_start_month ?? 10;
    // Servers that predate the target feature simply omit the field: 0 = no target.
    const targetPercent = p.target_preferences?.target_percent ?? 0;
    // Servers that predate weekly targets omit the cadence: monthly.
    const targetCadence: TargetCadence =
      p.target_preferences?.target_cadence === 'weekly' ? 'weekly' : 'monthly';
    return {
      linkedAccounts,
      schedule,
      trackingYearStartMonth: startMonth,
      targetPercent,
      targetCadence,
      holidayRegion: p.holiday_preferences?.region ?? '',
      holidayRegions: p.holiday_regions ?? [],
    };
  }

  async updateSchedule(schedule: SchedulePreferences): Promise<void> {
    await this.request('/api/v1/settings/schedule', {
      method: 'PUT',
      headers: this.headers(true),
      body: JSON.stringify({ data: schedule }),
    });
  }

  async updateTrackingYearStartMonth(startMonth: number): Promise<void> {
    await this.request('/api/v1/settings/calendar', {
      method: 'PUT',
      headers: this.headers(true),
      body: JSON.stringify({ data: { tracking_year_start_month: startMonth } }),
    });
  }

  // Saves the attendance target percentage (0 clears the target) and the
  // period it applies to.
  async updateTarget(percent: number, cadence: TargetCadence): Promise<void> {
    await this.request('/api/v1/settings/target', {
      method: 'PUT',
      headers: this.headers(true),
      body: JSON.stringify({
        data: { target_percent: percent, target_cadence: cadence },
      }),
    });
  }

  // Sets the region whose public holidays are prefilled ('' turns it off).
  async updateHolidayRegion(region: string): Promise<void> {
    await this.request('/api/v1/settings/holidays', {
      method: 'PUT',
      headers: this.headers(true),
      body: JSON.stringify({ data: { region } }),
    });
  }

  // Returns an Auth0 URL to link an additional social account (expires in 10m).
  async getAccountLinkUrl(): Promise<string> {
    const res = await this.request('/api/v1/account/link', {
      headers: this.headers(),
    });
    const p = (await res.json()) as { url?: string };
    if (!p.url) throw new ApiError('Server did not return a link URL.');
    return p.url;
  }

  // ---- Developer tokens ----

  async listTokens(): Promise<TokenInfo[]> {
    const res = await this.request('/api/v1/developer/tokens', {
      headers: this.headers(),
    });
    const p = (await res.json()) as {
      tokens?: { token_id: number; name: string; created_at: string }[];
    };
    return (p.tokens ?? []).map((t) => ({
      tokenId: t.token_id,
      name: t.name,
      createdAt: t.created_at,
    }));
  }

  async createToken(name: string): Promise<string> {
    const res = await this.request('/api/v1/developer/secret', {
      method: 'POST',
      headers: this.headers(true),
      body: JSON.stringify({ data: { name } }),
    });
    const p = (await res.json()) as { secret?: string };
    if (!p.secret) throw new ApiError('Server did not return a token.');
    return p.secret;
  }

  async revokeToken(tokenId: number): Promise<void> {
    await this.request(`/api/v1/developer/tokens/${tokenId}`, {
      method: 'DELETE',
      headers: this.headers(),
    });
  }

  // Best-effort revoke of the current token on sign-out. Plain fetch so it never
  // triggers onUnauthorized; errors are ignored.
  async logout(): Promise<void> {
    try {
      await fetch(this.url('/api/v1/auth/logout'), {
        method: 'POST',
        headers: this.headers(),
      });
    } catch {
      // sign-out proceeds locally regardless
    }
  }
}
