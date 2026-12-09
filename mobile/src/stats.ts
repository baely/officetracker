import { MonthDays } from './api';
import { trackingYear } from './dates';
import { AttendanceState, isOffice, isWorkDay } from './states';

export interface Stats {
  office: number; // days present in office (real + scheduled)
  total: number; // tracked work days (WFH + office, real + scheduled)
  percent: number; // office / total * 100
}

function empty(): Stats {
  return { office: 0, total: 0, percent: 0 };
}

function withPercent(office: number, total: number): Stats {
  return {
    office,
    total,
    percent: total > 0 ? (office / total) * 100 : 0,
  };
}

export function monthStats(days: MonthDays): Stats {
  let office = 0;
  let total = 0;
  for (const state of Object.values(days)) {
    if (isOffice(state)) office++;
    if (isWorkDay(state)) total++;
  }
  return withPercent(office, total);
}

// Aggregates every month in a fetched fiscal year.
export function yearStats(year: Record<number, MonthDays>): Stats {
  let office = 0;
  let total = 0;
  for (const days of Object.values(year)) {
    const s = monthStats(days);
    office += s.office;
    total += s.total;
  }
  return total === 0 ? empty() : withPercent(office, total);
}

export function formatPercent(percent: number): string {
  // Two decimals to match the web summary table.
  return `${percent.toFixed(2)}%`;
}

export interface TargetProgress extends Stats {
  // More office days needed this month to meet the target, projected over the
  // remaining untracked weekdays. 0 once the target is met.
  needed: number;
}

// Progress for the viewed month against the attendance target, mirroring the
// web form page: the month-end work-day count is what's tracked so far plus
// remaining untracked weekdays (today included), assumed to become work days.
export function targetProgress(
  days: MonthDays,
  targetPercent: number,
  year: number,
  month: number, // 1-12
  now: Date = new Date(),
): TargetProgress {
  const tracked = monthStats(days);

  let projectedTotal = tracked.total;
  const startOfToday = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  const daysInMonth = new Date(year, month, 0).getDate();
  for (let day = 1; day <= daysInMonth; day++) {
    if ((days[day] ?? AttendanceState.Untracked) !== AttendanceState.Untracked) {
      continue; // already tracked
    }
    const date = new Date(year, month - 1, day);
    if (date < startOfToday) continue; // past untracked days don't count
    const dow = date.getDay();
    if (dow === 0 || dow === 6) continue; // weekends
    projectedTotal++;
  }

  const needed = Math.max(
    0,
    Math.ceil((targetPercent / 100) * projectedTotal) - tracked.office,
  );
  return { ...tracked, needed };
}

export interface WeeklyTargetProgress {
  // The week containing today, when it overlaps the viewed month. `needed`
  // is projected over that week's remaining untracked weekdays.
  thisWeek: TargetProgress | null;
  // Weeks overlapping the viewed month that have ended and had work days.
  completedWeeks: number;
  // How many of those met the target.
  weeksOnTarget: number;
}

function addDays(date: Date, days: number): Date {
  return new Date(date.getFullYear(), date.getMonth(), date.getDate() + days);
}

// Progress against a weekly (Monday-Sunday) attendance target for the weeks
// overlapping the viewed month, mirroring the web calendar. Year data is
// loaded one tracking year at a time, so days of a week that fall outside the
// viewed month's tracking year count as untracked.
export function weeklyTargetProgress(
  yearData: Record<number, MonthDays>,
  targetPercent: number,
  year: number,
  month: number, // 1-12
  startMonth: number,
  now: Date = new Date(),
): WeeklyTargetProgress {
  const viewedFy = trackingYear(year, month, startMonth);
  const stateOn = (date: Date): AttendanceState => {
    const m = date.getMonth() + 1;
    if (trackingYear(date.getFullYear(), m, startMonth) !== viewedFy) {
      return AttendanceState.Untracked;
    }
    return yearData[m]?.[date.getDate()] ?? AttendanceState.Untracked;
  };

  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  const monthStart = new Date(year, month - 1, 1);
  const monthEnd = new Date(year, month, 0);

  const result: WeeklyTargetProgress = {
    thisWeek: null,
    completedWeeks: 0,
    weeksOnTarget: 0,
  };
  let monday = addDays(monthStart, -((monthStart.getDay() + 6) % 7));
  for (; monday <= monthEnd; monday = addDays(monday, 7)) {
    const sunday = addDays(monday, 6);
    let office = 0;
    let total = 0;
    let projectedTotal = 0;
    for (let date = monday; date <= sunday; date = addDays(date, 1)) {
      const state = stateOn(date);
      if (isOffice(state)) office++;
      if (isWorkDay(state)) total++;
      const dow = date.getDay();
      if (
        state === AttendanceState.Untracked &&
        date >= today &&
        dow !== 0 &&
        dow !== 6
      ) {
        projectedTotal++; // untracked weekday still to come: assume a work day
      }
    }
    projectedTotal += total;

    if (sunday < today) {
      if (total === 0) continue; // nothing to judge
      result.completedWeeks++;
      if (office * 100 >= targetPercent * total) result.weeksOnTarget++;
    } else if (monday <= today) {
      const needed = Math.max(
        0,
        Math.ceil((targetPercent / 100) * projectedTotal) - office,
      );
      result.thisWeek = { ...withPercent(office, total), needed };
    }
  }
  return result;
}
