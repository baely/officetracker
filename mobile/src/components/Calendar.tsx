import React from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { MonthDays, MonthHolidays } from '../api';
import { monthGrid, WEEKDAYS } from '../dates';
import { AttendanceState } from '../states';
import { colors, spacing } from '../theme';
import DayCell from './DayCell';

interface Props {
  year: number;
  month: number; // 1-12
  days: MonthDays;
  // Public holidays in this month, by day.
  holidays?: MonthHolidays;
  onCycle: (day: number, direction: 1 | -1) => void;
  // Display-only: render days without responding to taps (read-only server).
  readOnly?: boolean;
}

function Calendar({ year, month, days, holidays, onCycle, readOnly }: Props) {
  const weeks = monthGrid(year, month);

  return (
    <View>
      <View style={styles.weekdayRow}>
        {WEEKDAYS.map((w) => (
          <Text key={w} style={styles.weekday}>
            {w}
          </Text>
        ))}
      </View>
      {weeks.map((week, wi) => (
        <View key={wi} style={styles.week}>
          {week.map((cell, ci) => (
            <DayCell
              key={ci}
              day={cell.day}
              isToday={cell.isToday}
              holiday={cell.day != null && !!holidays?.[cell.day]}
              state={
                cell.day != null
                  ? days[cell.day] ?? AttendanceState.Untracked
                  : AttendanceState.Untracked
              }
              onPress={() => cell.day != null && onCycle(cell.day, 1)}
              onLongPress={() => cell.day != null && onCycle(cell.day, -1)}
              disabled={readOnly}
            />
          ))}
        </View>
      ))}
    </View>
  );
}

const styles = StyleSheet.create({
  weekdayRow: {
    flexDirection: 'row',
    marginBottom: spacing.xs,
  },
  // Plain text per column, centred so it still lines up with the day columns.
  weekday: {
    flex: 1,
    textAlign: 'center',
    fontSize: 12,
    fontWeight: '700',
    color: colors.textMuted,
    paddingVertical: spacing.xs,
  },
  week: {
    flexDirection: 'row',
  },
});

export default React.memo(Calendar);
