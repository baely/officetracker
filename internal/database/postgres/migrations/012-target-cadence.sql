-- Attendance target cadence: whether target_percent is measured per calendar
-- month or per week (Monday-Sunday). Existing targets stay monthly.
ALTER TABLE "user_preferences"
ADD COLUMN IF NOT EXISTS "target_cadence" TEXT NOT NULL DEFAULT 'monthly';
