import { Ionicons } from '@expo/vector-icons';
import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  ActivityIndicator,
  Alert,
  PanResponder,
  Pressable,
  RefreshControl,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
} from 'react-native';
import { Api, isUnauthorized, MonthDays, MonthHolidays, TargetCadence } from '../api';
import Calendar from '../components/Calendar';
import Header from '../components/Header';
import Legend from '../components/Legend';
import LocationPicker, { Coord } from '../components/LocationPicker';
import TargetBox from '../components/TargetBox';
import WorkLocationBanner from '../components/WorkLocationBanner';
import {
  addMonths,
  DEFAULT_TRACKING_YEAR_START_MONTH,
  formatMonthYear,
  MONTH_NAMES,
  thisMonth,
  trackingYear,
  ViewMonth,
} from '../dates';
import { enableWorkTracking } from '../location';
import { AttendanceState, cycleState } from '../states';
import {
  cacheStartMonth,
  Connection,
  DEFAULT_WORK_RADIUS,
  dismissWorkBanner,
  isWorkBannerDismissed,
  loadWorkLocation,
} from '../storage';
import { colors, radius, spacing } from '../theme';

interface Props {
  conn: Connection;
  onUnauthorized: () => void;
}

export default function CalendarScreen({ conn, onUnauthorized }: Props) {
  const api = useMemo(
    () => new Api(conn, onUnauthorized),
    [conn, onUnauthorized],
  );

  // Read-only servers can be browsed but never written to.
  const readOnly = conn.readOnly;

  const [view, setView] = useState<ViewMonth>(thisMonth());
  const [startMonth, setStartMonth] = useState(DEFAULT_TRACKING_YEAR_START_MONTH);
  // Attendance target (0 = none) and its cadence, fetched with the rest of settings.
  const [targetPercent, setTargetPercent] = useState(0);
  const [targetCadence, setTargetCadence] = useState<TargetCadence>('monthly');
  const fy = trackingYear(view.year, view.month, startMonth);

  // Loaded tracking year, keyed month (1-12) -> day -> state.
  const [yearData, setYearData] = useState<Record<number, MonthDays>>({});
  // Public holidays in the loaded tracking year, keyed month -> day -> name.
  const [holidays, setHolidays] = useState<Record<number, MonthHolidays>>({});
  const [notes, setNotes] = useState<Record<number, string>>({});
  const [loadedFy, setLoadedFy] = useState<number | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Local, possibly-unsaved note text for the current month.
  const [noteText, setNoteText] = useState('');

  // Work-location prompt + picker.
  const [showBanner, setShowBanner] = useState(false);
  const [pickerVisible, setPickerVisible] = useState(false);

  // Show the banner only when no work location is set and it wasn't dismissed.
  useEffect(() => {
    let cancelled = false;
    Promise.all([loadWorkLocation(), isWorkBannerDismissed()]).then(
      ([loc, dismissed]) => {
        if (!cancelled) setShowBanner(!loc && !dismissed);
      },
    );
    return () => {
      cancelled = true;
    };
  }, []);

  const onPickLocation = useCallback(
    async (coord: Coord, label?: string) => {
      setPickerVisible(false);
      setShowBanner(false);
      const background = await enableWorkTracking({
        latitude: coord.latitude,
        longitude: coord.longitude,
        radius: DEFAULT_WORK_RADIUS,
        label,
      });
      if (!background) {
        Alert.alert(
          'Work location saved',
          'To mark office days while the app is closed, allow "Always" location access for Officetracker in your device settings.',
        );
      }
    },
    [],
  );

  const dismissBanner = useCallback(() => {
    setShowBanner(false);
    dismissWorkBanner();
  }, []);

  // Live refs so optimistic callbacks read current state (not a stale closure)
  // and a late refetch can confirm we're still on the same tracking year.
  const fyRef = useRef(fy);
  fyRef.current = fy;
  const yearDataRef = useRef(yearData);
  yearDataRef.current = yearData;

  // Best-effort fetch of the start month. Plain Api (no onUnauthorized) so an
  // older server that 401s /settings just keeps the default instead of logging out.
  useEffect(() => {
    let cancelled = false;
    new Api(conn)
      .getSettings()
      .then((s) => {
        if (!cancelled) {
          setStartMonth(s.trackingYearStartMonth);
          setTargetPercent(s.targetPercent);
          setTargetCadence(s.targetCadence);
        }
        // Cache for the background geofence task, which can't fetch settings.
        cacheStartMonth(s.trackingYearStartMonth);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [conn]);

  const load = useCallback(
    async (targetFy: number, isRefresh = false) => {
      if (isRefresh) setRefreshing(true);
      else setLoading(true);
      setError(null);
      try {
        const [year, yearNotes] = await Promise.all([
          api.getYearDetail(targetFy),
          api.getNotes(targetFy),
        ]);
        setYearData(year.days);
        setHolidays(year.holidays);
        setNotes(yearNotes);
        setLoadedFy(targetFy);
      } catch (e: any) {
        setError(e?.message ?? 'Failed to load data.');
      } finally {
        setLoading(false);
        setRefreshing(false);
      }
    },
    [api],
  );

  // Load whenever we cross into a different fiscal year.
  useEffect(() => {
    if (loadedFy !== fy) {
      load(fy);
    }
  }, [fy, loadedFy, load]);

  // Keep the note editor in sync with the selected month.
  useEffect(() => {
    setNoteText(notes[view.month] ?? '');
  }, [notes, view.month]);

  const days: MonthDays = yearData[view.month] ?? {};
  const monthHolidays: MonthHolidays = holidays[view.month] ?? {};
  const holidayDays = Object.keys(monthHolidays)
    .map(Number)
    .sort((a, b) => a - b);

  const onCycle = useCallback(
    (day: number, direction: 1 | -1) => {
      if (readOnly) return;
      // Read the live value so rapid taps don't cycle/revert from a stale closure.
      const current =
        yearDataRef.current[view.month]?.[day] ?? AttendanceState.Untracked;
      const next = cycleState(current, direction);
      const targetFy = fy;

      // Optimistic update.
      setYearData((prev) => {
        const month = { ...(prev[view.month] ?? {}) };
        month[day] = next;
        return { ...prev, [view.month]: month };
      });

      api
        .putDay(view.year, view.month, day, next)
        .then(() => {
          // Clearing a day may reveal a server-computed scheduled state; refetch,
          // but only apply it if we haven't since navigated to another year.
          if (next === AttendanceState.Untracked) {
            return api.getYearDetail(targetFy).then((data) => {
              if (fyRef.current === targetFy) {
                setYearData(data.days);
                setHolidays(data.holidays);
              }
            });
          }
        })
        .catch((e: any) => {
          // Revert just this day on failure.
          setYearData((prev) => {
            const month = { ...(prev[view.month] ?? {}) };
            month[day] = current;
            return { ...prev, [view.month]: month };
          });
          // On 401/403 the app is already signing out; don't also alert.
          if (!isUnauthorized(e)) {
            Alert.alert('Could not save', e?.message ?? 'Please try again.');
          }
        });
    },
    [api, view, fy, readOnly],
  );

  const saveNote = useCallback(() => {
    if (readOnly) return;
    const text = noteText;
    const prev = notes[view.month] ?? '';
    if (prev === text) return;
    setNotes((n) => ({ ...n, [view.month]: text }));
    api.putNote(view.year, view.month, text).catch((e: any) => {
      if (isUnauthorized(e)) return;
      setNotes((n) => ({ ...n, [view.month]: prev })); // revert on failure
      Alert.alert('Could not save note', e?.message ?? 'Please try again.');
    });
  }, [api, noteText, notes, view, readOnly]);

  // Save any pending note before leaving the current month.
  const go = (delta: number) => {
    saveNote();
    setView((v) => addMonths(v, delta));
  };
  const goToday = () => {
    saveNote();
    setView(thisMonth());
  };

  // Switching tabs unmounts this screen before the note field can blur, so
  // flush any pending note on unmount too (via a ref to dodge a stale closure).
  const saveNoteRef = useRef(saveNote);
  saveNoteRef.current = saveNote;
  useEffect(
    () => () => {
      saveNoteRef.current();
    },
    [],
  );

  // Swipe the calendar left/right to change months. Built once; reads the
  // latest navigation handler through a ref to avoid a stale closure.
  const goRef = useRef(go);
  goRef.current = go;
  const monthSwipe = useRef(
    PanResponder.create({
      // Only claim clearly-horizontal drags so day taps and vertical scroll
      // keep working.
      onMoveShouldSetPanResponder: (_e, g) =>
        Math.abs(g.dx) > 20 && Math.abs(g.dx) > Math.abs(g.dy) * 1.5,
      onPanResponderRelease: (_e, g) => {
        if (g.dx <= -50) goRef.current(1); // swipe left → next month
        else if (g.dx >= 50) goRef.current(-1); // swipe right → previous month
      },
    }),
  ).current;

  return (
    <View style={styles.screen}>
      {/* Fixed nav bar — pull-to-refresh only scrolls the content below it. */}
      <Header />

      <ScrollView
        style={styles.flex}
        contentContainerStyle={styles.content}
        keyboardShouldPersistTaps="handled"
        keyboardDismissMode="interactive"
        automaticallyAdjustKeyboardInsets
        refreshControl={
          <RefreshControl
            refreshing={refreshing}
            onRefresh={() => load(fy, true)}
            tintColor={colors.textMuted}
          />
        }
      >
        <View style={styles.body}>
        {showBanner && !readOnly && (
          <WorkLocationBanner
            onPress={() => setPickerVisible(true)}
            onDismiss={dismissBanner}
          />
        )}
      <View style={styles.calendarNav}>
        <Pressable
          onPress={() => go(-1)}
          style={({ pressed }) => [styles.navBtn, pressed && styles.pressed]}
          hitSlop={8}
        >
          <Ionicons name="chevron-back" size={22} color={colors.text} />
        </Pressable>
        <Pressable onPress={goToday} hitSlop={8}>
          <Text style={styles.monthYear}>
            {MONTH_NAMES[view.month - 1]} {view.year}
          </Text>
        </Pressable>
        <Pressable
          onPress={() => go(1)}
          style={({ pressed }) => [styles.navBtn, pressed && styles.pressed]}
          hitSlop={8}
        >
          <Ionicons name="chevron-forward" size={22} color={colors.text} />
        </Pressable>
      </View>

      {loading ? (
        <View style={styles.loading}>
          <ActivityIndicator color={colors.textMuted} />
        </View>
      ) : error ? (
        <View style={styles.errorBox}>
          <Text style={styles.errorText}>{error}</Text>
          <Pressable onPress={() => load(fy)} style={styles.retry}>
            <Text style={styles.retryText}>Retry</Text>
          </Pressable>
        </View>
      ) : (
        <>
          <View {...monthSwipe.panHandlers}>
            <Calendar
              year={view.year}
              month={view.month}
              days={days}
              holidays={monthHolidays}
              onCycle={onCycle}
              readOnly={readOnly}
            />
          </View>

          {holidayDays.length > 0 && (
            <Text style={styles.tip}>
              Public holidays:{' '}
              {holidayDays
                .map(
                  (day) =>
                    `${day} ${MONTH_NAMES[view.month - 1].slice(0, 3)} ${monthHolidays[day]}`,
                )
                .join(' \u00b7 ')}
            </Text>
          )}

          <Text style={styles.tip}>
            Tap a day to cycle through home, office and other; long-press to go
            back.
          </Text>
          <View style={styles.legendWrap}>
            <Legend />
          </View>

          <View style={styles.section}>
            <Text style={styles.heading}>Notes</Text>
            <TextInput
              style={styles.notes}
              value={noteText}
              onChangeText={setNoteText}
              onBlur={saveNote}
              editable={!readOnly}
              placeholder={`Notes for ${formatMonthYear(view)}…`}
              placeholderTextColor={colors.textFaint}
              multiline
              textAlignVertical="top"
            />
          </View>

          {/* On a read-only server there's no way to set a target, so only
              show the section when one exists. */}
          {(!readOnly || targetPercent > 0) && (
            <View style={styles.section}>
              <Text style={styles.heading}>Target</Text>
              <TargetBox
                yearData={yearData}
                targetPercent={targetPercent}
                cadence={targetCadence}
                year={view.year}
                month={view.month}
                startMonth={startMonth}
              />
            </View>
          )}
        </>
      )}
        </View>
      </ScrollView>

      <LocationPicker
        visible={pickerVisible}
        onClose={() => setPickerVisible(false)}
        onSelect={onPickLocation}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.surface },
  flex: { flex: 1, backgroundColor: colors.surface },
  content: {
    paddingBottom: spacing.xl * 2,
  },
  body: {
    padding: spacing.lg,
  },
  calendarNav: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    marginTop: spacing.lg,
    marginBottom: spacing.md,
    // Match the 3px padding inside each day cell so the arrows line up with the
    // Monday and Sunday columns below.
    paddingHorizontal: 3,
  },
  navBtn: {
    width: 44,
    height: 36,
    alignItems: 'center',
    justifyContent: 'center',
    borderRadius: radius.md,
    backgroundColor: colors.cellBg,
  },
  monthYear: {
    fontSize: 22,
    fontWeight: '700',
    color: colors.text,
  },
  pressed: { opacity: 0.6 },
  loading: {
    paddingVertical: spacing.xl * 2,
  },
  errorBox: {
    paddingVertical: spacing.xl,
    alignItems: 'center',
  },
  errorText: {
    color: colors.danger,
    textAlign: 'center',
    marginBottom: spacing.md,
  },
  retry: {
    borderRadius: radius.md,
    backgroundColor: colors.cellBg,
    paddingVertical: spacing.sm,
    paddingHorizontal: spacing.lg,
  },
  retryText: {
    color: colors.text,
    fontWeight: '600',
  },
  tip: {
    marginTop: spacing.md,
    textAlign: 'center',
    fontSize: 12,
    color: colors.textFaint,
    lineHeight: 17,
  },
  legendWrap: {
    marginTop: spacing.md,
  },
  section: {
    marginTop: spacing.xl,
  },
  heading: {
    fontSize: 18,
    fontWeight: '700',
    color: colors.text,
    marginBottom: spacing.sm,
  },
  notes: {
    minHeight: 96,
    borderRadius: radius.lg,
    padding: spacing.lg,
    fontSize: 15,
    color: colors.text,
    backgroundColor: colors.fieldBg,
    lineHeight: 21,
  },
});
