import React from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { MonthDays, TargetCadence } from '../api';
import { targetProgress, weeklyTargetProgress } from '../stats';
import { colors, radius, spacing } from '../theme';

interface Props {
  // The loaded tracking year, keyed month (1-12) -> day -> state.
  yearData: Record<number, MonthDays>;
  targetPercent: number; // 0 = no target set
  cadence: TargetCadence;
  year: number;
  month: number; // 1-12
  startMonth: number; // tracking-year start month (1-12)
}

// Attendance target progress for the viewed month, mirroring the web
// calendar's target box: days-needed first, then tracked progress. A weekly
// target reports on the current week, then on the month's completed weeks.
function TargetBox({ yearData, targetPercent, cadence, year, month, startMonth }: Props) {
  if (targetPercent <= 0) {
    return (
      <View style={styles.box}>
        <Text style={styles.line}>
          No attendance target set. You can set one in Settings.
        </Text>
      </View>
    );
  }

  if (cadence === 'weekly') {
    const w = weeklyTargetProgress(yearData, targetPercent, year, month, startMonth);
    return (
      <View style={styles.box}>
        {w.thisWeek && (
          <>
            <Text style={styles.line}>
              {w.thisWeek.needed > 0 ? (
                <>
                  <Text style={styles.num}>{w.thisWeek.needed}</Text> more office{' '}
                  {w.thisWeek.needed === 1 ? 'day' : 'days'} needed this week.
                </>
              ) : (
                'Target met for this week.'
              )}
            </Text>
            <Text style={styles.line}>
              In office <Text style={styles.num}>{w.thisWeek.office}</Text> of{' '}
              <Text style={styles.num}>{w.thisWeek.total}</Text> tracked days this
              week (<Text style={styles.num}>{w.thisWeek.percent.toFixed(1)}%</Text>).
            </Text>
          </>
        )}
        {w.completedWeeks === 1 ? (
          <Text style={styles.line}>
            The one finished week this month{' '}
            {w.weeksOnTarget === 1 ? 'met' : 'missed'} the target.
          </Text>
        ) : w.completedWeeks > 1 ? (
          <Text style={styles.line}>
            Target met in <Text style={styles.num}>{w.weeksOnTarget}</Text> of{' '}
            <Text style={styles.num}>{w.completedWeeks}</Text> finished weeks
            this month.
          </Text>
        ) : (
          !w.thisWeek && (
            <Text style={styles.line}>
              No finished weeks this month yet.
            </Text>
          )
        )}
      </View>
    );
  }

  const p = targetProgress(yearData[month] ?? {}, targetPercent, year, month);
  return (
    <View style={styles.box}>
      <Text style={styles.line}>
        {p.needed > 0 ? (
          <>
            <Text style={styles.num}>{p.needed}</Text> more office{' '}
            {p.needed === 1 ? 'day' : 'days'} needed this month.
          </>
        ) : (
          'Target met for this month.'
        )}
      </Text>
      <Text style={styles.line}>
        In office <Text style={styles.num}>{p.office}</Text> of{' '}
        <Text style={styles.num}>{p.total}</Text> tracked days (
        <Text style={styles.num}>{p.percent.toFixed(1)}%</Text>).
      </Text>
    </View>
  );
}

const styles = StyleSheet.create({
  box: {
    backgroundColor: colors.cellBg,
    borderRadius: radius.lg,
    padding: spacing.lg,
    gap: spacing.xs,
  },
  line: {
    fontSize: 14,
    color: colors.text,
    lineHeight: 20,
  },
  num: {
    fontWeight: '600',
  },
});

export default React.memo(TargetBox);
