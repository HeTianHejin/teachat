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
    task_type             VARCHAR(64) NOT NULL CHECK (task_type IN ('skill-review','tea-circle-analysis','source-research','human-review')),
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

CREATE INDEX IF NOT EXISTS idx_verifier_identities_user ON verifier_identities(user_id);
CREATE INDEX IF NOT EXISTS idx_verifier_identities_status ON verifier_identities(status);
CREATE INDEX IF NOT EXISTS idx_verifier_work_identity ON verifier_work_records(verifier_identity_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_verifier_work_subject ON verifier_work_records(subject_type, subject_uuid, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_verifier_work_task ON verifier_work_records(task_type, created_at DESC);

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
    1, 'skill-review', ap.model_family, ap.model_version, ap.provider, 'skill-review-v1', CURRENT_TIMESTAMP
FROM users u
JOIN agent_profiles ap ON ap.user_id = u.id
WHERE u.id = 3
ON CONFLICT (member_no) DO NOTHING;
