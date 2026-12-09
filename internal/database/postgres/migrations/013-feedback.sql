-- Feedback and bug reports submitted from the app ("kind" says which).
-- "contact" is an optional reply address the user chose to provide.
CREATE TABLE IF NOT EXISTS "feedback" (
    "feedback_id" SERIAL PRIMARY KEY,
    "user_id" INTEGER NOT NULL,
    "kind" TEXT NOT NULL,
    "message" TEXT NOT NULL,
    "page" TEXT NOT NULL DEFAULT '',
    "contact" TEXT NOT NULL DEFAULT '',
    "created_at" TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS "feedback_created_at_idx" ON "feedback" ("created_at");
