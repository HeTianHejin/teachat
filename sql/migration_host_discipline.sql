-- 主持人处罚与打码迁移（第一层：数据表 + 用户积分周期字段）
-- 可重复执行：表结构使用 IF NOT EXISTS，列使用 ADD COLUMN IF NOT EXISTS。
-- 依据：GUIDE-FEATURES/HOST_PUNISHMENT_MASKING_SPEC.md

-- ============================================
-- 0) 扩展见证者作业类型约束，允许主持人处置作业 host-discipline
-- ============================================
ALTER TABLE verifier_work_records DROP CONSTRAINT IF EXISTS verifier_work_records_task_type_check;
ALTER TABLE verifier_work_records ADD CONSTRAINT verifier_work_records_task_type_check
    CHECK (task_type IN ('skill-review','tea-circle-analysis','tea-speech-analysis','source-research','human-review','host-discipline'));

-- ============================================
-- 1) 用户积分周期字段
--    周期起点为注册时间点，按日对齐、365 天滚动（由应用层计算）。
-- ============================================
ALTER TABLE users ADD COLUMN IF NOT EXISTS discipline_points INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN IF NOT EXISTS discipline_period_start TIMESTAMPTZ;
ALTER TABLE users ADD COLUMN IF NOT EXISTS discipline_blacklisted BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE users ADD COLUMN IF NOT EXISTS discipline_blacklisted_at TIMESTAMPTZ;
ALTER TABLE users ADD COLUMN IF NOT EXISTS discipline_blacklisted_reason TEXT;

COMMENT ON COLUMN users.discipline_points IS '当前 365 天周期内累计违规扣分（0-12）';
COMMENT ON COLUMN users.discipline_period_start IS '当前积分周期开始时间（注册日 00:00 对齐）';
COMMENT ON COLUMN users.discipline_blacklisted IS '永久黑名单；不随积分周期清除';

-- ============================================
-- 2) 冻结状态表（可撤销状态，非布尔字段）
--    subject_type 复用茶语四类对象：objective / project / thread / taste
-- ============================================
CREATE TABLE IF NOT EXISTS host_freeze_states (
    id                    BIGSERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    subject_type          VARCHAR(16) NOT NULL CHECK (subject_type IN ('objective','project','thread','taste')),
    subject_uuid          VARCHAR(64) NOT NULL,
    status                VARCHAR(16) NOT NULL DEFAULT 'active' CHECK (status IN ('active','released')),
    reason                TEXT NOT NULL DEFAULT '',
    triggered_by_user_id  INTEGER REFERENCES users(id),
    verifier_identity_id  INTEGER REFERENCES verifier_identities(id),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    released_at           TIMESTAMPTZ,
    released_by_user_id   INTEGER REFERENCES users(id),
    released_reason       TEXT
);

CREATE INDEX IF NOT EXISTS idx_host_freeze_subject ON host_freeze_states(subject_type, subject_uuid, status);
COMMENT ON TABLE host_freeze_states IS '主持人冻结状态记录（可撤销）；冻结期间该茶台不能继续讨论';

-- ============================================
-- 3) 处罚记录表
--    level: warning(0) / minor(3) / yellow(6) / red(12)
--    red 必须 human_confirmed = true 才生效
-- ============================================
CREATE TABLE IF NOT EXISTS host_punishments (
    id                     BIGSERIAL PRIMARY KEY,
    uuid                   VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    punished_user_id       INTEGER NOT NULL REFERENCES users(id),
    subject_type           VARCHAR(16) NOT NULL CHECK (subject_type IN ('objective','project','thread','taste')),
    subject_uuid           VARCHAR(64) NOT NULL,
    level                  VARCHAR(16) NOT NULL CHECK (level IN ('warning','minor','yellow','red')),
    points                 INTEGER NOT NULL DEFAULT 0 CHECK (points >= 0),
    trigger_kind           VARCHAR(16) NOT NULL DEFAULT 'direct' CHECK (trigger_kind IN ('direct','accumulated')),
    action                 VARCHAR(64) NOT NULL DEFAULT '',
    rule_basis             VARCHAR(128) NOT NULL DEFAULT '',
    status                 VARCHAR(16) NOT NULL DEFAULT 'active' CHECK (status IN ('active','revoked','pending_confirm')),
    human_confirmed        BOOLEAN NOT NULL DEFAULT false,
    confirmed_by_user_id   INTEGER REFERENCES users(id),
    executed_by_user_id    INTEGER REFERENCES users(id),
    verifier_identity_id   INTEGER REFERENCES verifier_identities(id),
    reason                 TEXT NOT NULL DEFAULT '',
    created_at             TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    revoked_at             TIMESTAMPTZ,
    revoked_by_user_id     INTEGER REFERENCES users(id),
    revoked_reason         TEXT
);

CREATE INDEX IF NOT EXISTS idx_host_punishments_user ON host_punishments(punished_user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_host_punishments_subject ON host_punishments(subject_type, subject_uuid);
COMMENT ON TABLE host_punishments IS '主持人处罚记录；红牌须 human_confirmed=true 方生效';

-- ============================================
-- 4) 打码记录表
--    写入时固定一次打码结果；原文完整保留（受权限保护）
-- ============================================
CREATE TABLE IF NOT EXISTS host_masks (
    id                    BIGSERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    subject_type          VARCHAR(16) NOT NULL CHECK (subject_type IN ('objective','project','thread','taste')),
    subject_uuid          VARCHAR(64) NOT NULL,
    user_id               INTEGER REFERENCES users(id),
    original_text         TEXT NOT NULL DEFAULT '',
    masked_text           TEXT NOT NULL DEFAULT '',
    mask_ratio            NUMERIC(4,2) NOT NULL DEFAULT 0.60 CHECK (mask_ratio > 0 AND mask_ratio <= 1),
    triggered_by_user_id  INTEGER REFERENCES users(id),
    verifier_identity_id  INTEGER REFERENCES verifier_identities(id),
    rule_basis            VARCHAR(128) NOT NULL DEFAULT '',
    status                VARCHAR(16) NOT NULL DEFAULT 'active' CHECK (status IN ('active','revoked')),
    appealable            BOOLEAN NOT NULL DEFAULT true,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    revoked_at            TIMESTAMPTZ,
    revoked_by_user_id    INTEGER REFERENCES users(id),
    revoked_reason        TEXT
);

CREATE INDEX IF NOT EXISTS idx_host_masks_subject ON host_masks(subject_type, subject_uuid);
COMMENT ON TABLE host_masks IS '局部打码记录；打码结果写入时固定一次，原文保留用于复核';

-- ============================================
-- 5) 申诉记录表
-- ============================================
CREATE TABLE IF NOT EXISTS host_appeals (
    id                     BIGSERIAL PRIMARY KEY,
    uuid                   VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    appeal_kind            VARCHAR(16) NOT NULL CHECK (appeal_kind IN ('punishment','mask','freeze')),
    target_uuid            VARCHAR(64) NOT NULL,
    appellant_user_id      INTEGER NOT NULL REFERENCES users(id),
    statement              TEXT NOT NULL DEFAULT '',
    status                 VARCHAR(16) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','accepted','rejected')),
    reviewer_user_id       INTEGER REFERENCES users(id),
    review_note            TEXT,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    reviewed_at            TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_host_appeals_target ON host_appeals(appeal_kind, target_uuid, created_at DESC);
COMMENT ON TABLE host_appeals IS '对处罚/打码/冻结的申诉记录；由非执行者复核';
