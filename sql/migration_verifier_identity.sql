-- 见证者身份与作业记录迁移
-- 可重复执行：表结构使用 IF NOT EXISTS，身份号使用 ON CONFLICT。

CREATE TABLE IF NOT EXISTS verifier_identities (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    member_no             INTEGER NOT NULL UNIQUE CHECK (member_no >= 1),
    display_name          VARCHAR(128) NOT NULL,
    identity_kind         VARCHAR(16) NOT NULL CHECK (identity_kind IN ('human', 'agent')),
    user_id               INTEGER UNIQUE REFERENCES users(id) ON DELETE SET NULL,
    agent_profile_id      INTEGER UNIQUE REFERENCES agent_profiles(id) ON DELETE SET NULL,
    status                INTEGER NOT NULL DEFAULT 1 CHECK (status BETWEEN 1 AND 3),
    work_scopes           VARCHAR(500) NOT NULL DEFAULT '',
    model_family          VARCHAR(128) NOT NULL DEFAULT '',
    model_version         VARCHAR(128) NOT NULL DEFAULT '',
    provider              VARCHAR(128) NOT NULL DEFAULT '',
    policy_version        VARCHAR(128) NOT NULL DEFAULT '',
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    activated_at          TIMESTAMPTZ,
    retired_at            TIMESTAMPTZ,
    retired_reason        TEXT,
    updated_at            TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS verifier_work_records (
    id                    BIGSERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    verifier_identity_id  INTEGER NOT NULL REFERENCES verifier_identities(id),
    executing_user_id     INTEGER REFERENCES users(id),
    task_type             VARCHAR(64) NOT NULL CHECK (task_type IN ('skill-review','tea-circle-analysis','tea-speech-analysis','source-research','human-review')),
    subject_type          VARCHAR(64) NOT NULL,
    subject_uuid          VARCHAR(64) NOT NULL,
    action                VARCHAR(32) NOT NULL CHECK (action IN ('approve','reject','suggest','defer','retry','retire')),
    outcome               VARCHAR(32) NOT NULL CHECK (outcome IN ('submitted','approved','rejected','deferred','failed','recorded')),
    reason                TEXT NOT NULL DEFAULT '',
    evidence_summary      TEXT NOT NULL DEFAULT '',
    model_family          VARCHAR(128) NOT NULL DEFAULT '',
    model_version         VARCHAR(128) NOT NULL DEFAULT '',
    provider              VARCHAR(128) NOT NULL DEFAULT '',
    policy_version        VARCHAR(128) NOT NULL DEFAULT '',
    confidence            NUMERIC(5,4),
    input_hash            VARCHAR(64),
    output_hash           VARCHAR(64),
    started_at            TIMESTAMPTZ,
    finished_at           TIMESTAMPTZ,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS tea_speech_analyses (
    id                BIGSERIAL PRIMARY KEY,
    uuid              VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    subject_type      VARCHAR(16) NOT NULL CHECK (subject_type IN ('objective','project','thread','taste')),
    subject_uuid      VARCHAR(64) NOT NULL,
    title             VARCHAR(255) NOT NULL DEFAULT '',
    status            VARCHAR(16) NOT NULL CHECK (status IN ('atomic','multiple','unclear')),
    core_claim        TEXT NOT NULL DEFAULT '',
    suggested_split   TEXT NOT NULL DEFAULT '',
    clarifications    TEXT NOT NULL DEFAULT '',
    stance_suitable   BOOLEAN NOT NULL DEFAULT false,
    provider_summary  TEXT NOT NULL DEFAULT '',
    confidence        NUMERIC(5,4),
    input_hash        VARCHAR(64),
    confirmed         BOOLEAN NOT NULL DEFAULT false,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at        TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS verifier_task_leases (
    id                    BIGSERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    task_type             VARCHAR(64) NOT NULL,
    subject_type          VARCHAR(64) NOT NULL,
    subject_uuid          VARCHAR(64) NOT NULL,
    lease_identity_id     INTEGER NOT NULL REFERENCES verifier_identities(id),
    lease_user_id         INTEGER NOT NULL REFERENCES users(id),
    status                VARCHAR(16) NOT NULL CHECK (status IN ('active','completed','released','expired')),
    lease_token           VARCHAR(64) NOT NULL,
    attempt               INTEGER NOT NULL DEFAULT 1 CHECK (attempt >= 1),
    lease_expires_at      TIMESTAMPTZ NOT NULL,
    completed_at          TIMESTAMPTZ,
    released_at           TIMESTAMPTZ,
    failure_reason        TEXT NOT NULL DEFAULT '',
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS verifier_independent_opinions (
    id                    BIGSERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    task_type             VARCHAR(64) NOT NULL,
    subject_type          VARCHAR(64) NOT NULL,
    subject_uuid          VARCHAR(64) NOT NULL,
    verifier_identity_id  INTEGER NOT NULL REFERENCES verifier_identities(id),
    executing_user_id     INTEGER NOT NULL REFERENCES users(id),
    analysis_uuid         VARCHAR(64),
    work_record_uuid     VARCHAR(64),
    status                VARCHAR(16) NOT NULL CHECK (status IN ('recorded','adopted','rejected')),
    suggestion            TEXT NOT NULL DEFAULT '',
    evidence_summary      TEXT NOT NULL DEFAULT '',
    confidence            NUMERIC(5,4),
    input_hash            VARCHAR(64),
    output_hash           VARCHAR(64),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_verifier_identities_user ON verifier_identities(user_id);
CREATE INDEX IF NOT EXISTS idx_verifier_identities_status ON verifier_identities(status);
CREATE INDEX IF NOT EXISTS idx_verifier_work_identity ON verifier_work_records(verifier_identity_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_verifier_work_subject ON verifier_work_records(subject_type, subject_uuid, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_verifier_work_task ON verifier_work_records(task_type, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_tea_speech_subject ON tea_speech_analyses(subject_type, subject_uuid, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_tea_speech_status ON tea_speech_analyses(status, created_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS idx_verifier_task_active_unique
    ON verifier_task_leases(task_type, subject_type, subject_uuid)
    WHERE status = 'active';
CREATE INDEX IF NOT EXISTS idx_verifier_task_expiry ON verifier_task_leases(status, lease_expires_at);
CREATE INDEX IF NOT EXISTS idx_verifier_opinions_subject ON verifier_independent_opinions(subject_type, subject_uuid, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_verifier_opinions_identity ON verifier_independent_opinions(verifier_identity_id, created_at DESC);

INSERT INTO verifier_identities (
    member_no, display_name, identity_kind, user_id, agent_profile_id,
    status, work_scopes, model_family, model_version, provider, policy_version, activated_at
)
VALUES (
    1, '见证者1号·李纨', 'human', 2, NULL,
    1, 'skill-review', '', '', '', 'human-verifier-v1', CURRENT_TIMESTAMP
)
ON CONFLICT (member_no) DO NOTHING;

INSERT INTO verifier_identities (
    member_no, display_name, identity_kind, user_id, agent_profile_id,
    status, work_scopes, model_family, model_version, provider, policy_version, activated_at
)
SELECT
    2, '见证者2号·AGI技能审核', 'agent', u.id, ap.id,
    1, 'skill-review,tea-speech-analysis', ap.model_family, ap.model_version, ap.provider, 'skill-review-v1,tea-speech-analysis-v1', CURRENT_TIMESTAMP
FROM users u
JOIN agent_profiles ap ON ap.user_id = u.id
WHERE u.id = 3
ON CONFLICT (member_no) DO NOTHING;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'verifier_work_records_task_type_check') THEN
        ALTER TABLE verifier_work_records DROP CONSTRAINT verifier_work_records_task_type_check;
    END IF;
END $$;
ALTER TABLE verifier_work_records
    ADD CONSTRAINT verifier_work_records_task_type_check
    CHECK (task_type IN ('skill-review','tea-circle-analysis','tea-speech-analysis','source-research','human-review'));
