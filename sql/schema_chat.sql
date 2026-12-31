-- TeaChat 核心业务 schema
-- 可独立重建；完整数据库重建请执行 sql/schema.sql。

DROP SCHEMA IF EXISTS chat CASCADE;
CREATE SCHEMA chat;
SET search_path TO chat, public;

-- ============================================
-- 核心用户与组织表
-- ============================================

-- 用户表
CREATE TABLE users (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    name                  VARCHAR(255),
    family_name           VARCHAR(255),
    given_name            VARCHAR(255),
    alias_name            VARCHAR(255),
    email                 VARCHAR(255) NOT NULL UNIQUE,
    password              VARCHAR(255) NOT NULL,
    biography             TEXT,
    role                  VARCHAR(64),
    gender                INTEGER,
    avatar                VARCHAR(255),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 家庭表
CREATE TABLE families (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(255) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    author_id             INTEGER,
    name                  VARCHAR(255),
    introduction          TEXT,
    is_married            BOOLEAN DEFAULT true,
    has_child             BOOLEAN,
    husband_from_family_id INTEGER DEFAULT 0,
    wife_from_family_id   INTEGER DEFAULT 0,
    status                INTEGER DEFAULT 1,
    logo                  VARCHAR(255) DEFAULT 'familyLogo',
    is_open               BOOLEAN DEFAULT true,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    deleted_at            TIMESTAMPTZ,
    perspective_user_id   INTEGER
);

COMMENT ON COLUMN families.perspective_user_id IS '视角所属用户ID，表示这是谁眼中的家庭，默认等于author_id';

-- 家庭消息偏好表
CREATE TABLE family_message_preferences (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    user_id               INTEGER REFERENCES users(id),
    family_id             INTEGER REFERENCES families(id),
    receive_messages      BOOLEAN DEFAULT true,
    notification_type     INTEGER DEFAULT 2,
    muted_until           TIMESTAMPTZ,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

COMMENT ON TABLE family_message_preferences IS '家庭消息偏好设置，用户可以选择接收哪些家庭成员的消息';
COMMENT ON COLUMN family_message_preferences.notification_type IS '0-关闭, 1-仅重要, 2-全部';

-- 家庭关联表（用于利益回避机制,风险控制等）
CREATE TABLE family_relations (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    family_id_1           INTEGER REFERENCES families(id),
    family_id_2           INTEGER REFERENCES families(id),
    relation_type         INTEGER NOT NULL,
    confirmed_by          INTEGER REFERENCES users(id),
    status                INTEGER DEFAULT 0,
    note                  TEXT,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    deleted_at            TIMESTAMPTZ
);

COMMENT ON TABLE family_relations IS '家庭关联表，用于识别三代以内近亲关系实现利益回避';
COMMENT ON COLUMN family_relations.relation_type IS '1-同一家庭不同视角, 2-前后家庭, 3-父母子女, 4-领养关系, 5-兄弟姐妹';
COMMENT ON COLUMN family_relations.status IS '0-单方声明, 1-双方确认, 2-已拒绝';

-- 团队表
-- 层级关系通过groups和group_members表管理
CREATE TABLE teams (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    name                  VARCHAR(255),
    mission               TEXT,
    founder_id            INTEGER REFERENCES users(id),
    class                 INTEGER,
    nature                INTEGER DEFAULT 0,
    abbreviation          VARCHAR(255),
    logo                  VARCHAR(255) DEFAULT 'teamLogo',
    tags                  VARCHAR(500),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    deleted_at            TIMESTAMPTZ
);
-- 为teams表添加is_private字段
-- 私密团队不公开显示，但可以接收通知和作业进度
ALTER TABLE teams ADD COLUMN IF NOT EXISTS is_private BOOLEAN DEFAULT false;
COMMENT ON COLUMN teams.is_private IS '是否私密：true-私密团队（不公开但可接收通知），false-公开团队';
-- 为is_private字段创建索引以优化查询
CREATE INDEX IF NOT EXISTS idx_teams_is_private ON teams(is_private);
-- 复合索引优化常见查询（class + is_private + deleted_at）
CREATE INDEX IF NOT EXISTS idx_teams_class_private_deleted ON teams(class, is_private, deleted_at);
-- nature字段索引
CREATE INDEX IF NOT EXISTS idx_teams_nature ON teams(nature);
CREATE INDEX IF NOT EXISTS idx_teams_nature_class ON teams(nature, class);

-- 为teams表添加行业分类字段（职业团队专用）
-- primary_industry_tag_id：主行业标签 id（对应 industry_tags.id，0 表示未设置，即业余团队）
-- industry_path：行业代码路径，如 "C/C13"，用于按 code 前缀上卷搜索（门类搜索命中其下大类/中类/小类）
ALTER TABLE teams ADD COLUMN IF NOT EXISTS primary_industry_tag_id INTEGER NOT NULL DEFAULT 0;
ALTER TABLE teams ADD COLUMN IF NOT EXISTS industry_path VARCHAR(64) NOT NULL DEFAULT '';
-- 行业代码路径前缀搜索索引
CREATE INDEX IF NOT EXISTS idx_teams_industry_path ON teams(industry_path varchar_pattern_ops);
COMMENT ON COLUMN teams.primary_industry_tag_id IS '主行业标签 id（industry_tags.id），仅职业团队有值；0 表示未设置';
COMMENT ON COLUMN teams.industry_path IS '行业代码路径，如 "C/C13"，以 / 分隔，用于 code 前缀上卷搜索';

-- 团队成员表
CREATE TABLE team_members (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    team_id               INTEGER REFERENCES teams(id),
    user_id               INTEGER REFERENCES users(id),
    role                  INTEGER DEFAULT 0,
    status                INTEGER DEFAULT 1,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    deleted_at            TIMESTAMPTZ
);

-- AGI 代理账号申报表
-- 与 users 一对一：只有 role = 'AGI' 的用户才拥有记录。
-- 公开申报的内容均可修改，但赞助团队与赞助人是责任归属，撤销时写入 revoked_at。
CREATE TABLE agent_profiles (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    user_id               INTEGER NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    sponsor_team_id       INTEGER NOT NULL REFERENCES teams(id),
    sponsor_user_id       INTEGER NOT NULL REFERENCES users(id),
    model_family          VARCHAR(128) NOT NULL,
    model_version         VARCHAR(128) NOT NULL,
    provider              VARCHAR(128) NOT NULL DEFAULT '',
    agency_scope          VARCHAR(500) NOT NULL DEFAULT '',
    autonomy_level        INTEGER NOT NULL DEFAULT 1,
    declared_at           TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    revoked_at            TIMESTAMPTZ,
    revoked_reason        TEXT
);

CREATE INDEX idx_agent_profiles_sponsor_team ON agent_profiles(sponsor_team_id);
CREATE INDEX idx_agent_profiles_sponsor_user ON agent_profiles(sponsor_user_id);

COMMENT ON TABLE agent_profiles IS 'AGI代理账号的公开申报资料，赞助团队与赞助人承担背书责任';
COMMENT ON COLUMN agent_profiles.agency_scope IS '代理范围白名单，逗号分隔：read,post,thread,trade,sign,review';
COMMENT ON COLUMN agent_profiles.autonomy_level IS '自主程度：1-辅助，2-受监督，3-自主';
COMMENT ON COLUMN agent_profiles.revoked_at IS '赞助关系撤销时间，NULL表示有效';

-- 集团表
-- 用于管理多个团队的集合，支持复杂的多团队协作场景
CREATE TABLE groups (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    name                  VARCHAR(255) NOT NULL,
    abbreviation          VARCHAR(255),
    mission               TEXT,
    founder_id            INTEGER REFERENCES users(id),
    first_team_id         INTEGER REFERENCES teams(id),
    class                 INTEGER DEFAULT 1,
    nature                INTEGER DEFAULT 0,
    logo                  VARCHAR(255),
    tags                  VARCHAR(500),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    deleted_at            TIMESTAMPTZ
);

-- 某个team加入某个group记录
-- 注意：一个team只能加入一个group一次，已加入的team不能再加入其他group
CREATE TABLE team_group_memberships (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    group_id              INTEGER REFERENCES groups(id),
    team_id               INTEGER REFERENCES teams(id) UNIQUE,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 集团成员表
-- 记录团队在集团中的成员资格和层级关系
CREATE TABLE group_members (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    group_id              INTEGER REFERENCES groups(id),
    team_id               INTEGER REFERENCES teams(id),
    level                 INTEGER DEFAULT 1,
    role                  INTEGER DEFAULT 0,
    status                INTEGER DEFAULT 1,
    user_id               INTEGER REFERENCES users(id),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    deleted_at            TIMESTAMPTZ
);

-- 集团邀请函表
CREATE TABLE group_invitations (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    group_id              INTEGER REFERENCES groups(id),
    team_id               INTEGER REFERENCES teams(id),
    invite_word           TEXT,
    role                  INTEGER DEFAULT 0,
    level                 INTEGER DEFAULT 2,
    status                INTEGER DEFAULT 0,
    author_user_id        INTEGER REFERENCES users(id),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 集团邀请函回复表
CREATE TABLE group_invitation_replies (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    invitation_id         INTEGER REFERENCES group_invitations(id),
    user_id               INTEGER REFERENCES users(id),
    reply_word            TEXT,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 行业分类白名单表（参考《国民经济行业分类》GB/T 4754—2017）
-- 自引用树：level 1=门类(20) 2=大类(97) 3=中类(473) 4=小类(1380)
-- 用于约束职业团队的标签必须从该白名单中选取
CREATE TABLE industry_tags (
    id                    SERIAL PRIMARY KEY,
    code                  VARCHAR(8) NOT NULL UNIQUE,
    name                  VARCHAR(100) NOT NULL,
    level                 SMALLINT NOT NULL,
    parent_id             INTEGER REFERENCES industry_tags(id),
    category              VARCHAR(20),
    description           TEXT,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 创建索引
CREATE INDEX IF NOT EXISTS idx_group_invitations_group_id ON group_invitations(group_id);
CREATE INDEX IF NOT EXISTS idx_group_invitations_team_id ON group_invitations(team_id);
CREATE INDEX IF NOT EXISTS idx_group_invitations_status ON group_invitations(status);
CREATE INDEX IF NOT EXISTS idx_group_invitation_replies_invitation_id ON group_invitation_replies(invitation_id);
CREATE INDEX IF NOT EXISTS idx_group_invitation_replies_user_id ON group_invitation_replies(user_id);
CREATE INDEX IF NOT EXISTS idx_industry_tags_category ON industry_tags(category);
CREATE INDEX IF NOT EXISTS idx_industry_tags_name ON industry_tags(name);
CREATE INDEX IF NOT EXISTS idx_industry_tags_parent_id ON industry_tags(parent_id);
CREATE INDEX IF NOT EXISTS idx_industry_tags_level ON industry_tags(level);

-- 添加注释
COMMENT ON TABLE group_invitations IS '集团邀请函表';
COMMENT ON TABLE group_invitation_replies IS '集团邀请函回复表';
COMMENT ON TABLE industry_tags IS '职业团队行业分类白名单表（参考《国民经济行业分类》GB/T 4754—2017），自引用树：门类/大类/中类/小类';
COMMENT ON COLUMN industry_tags.code IS '完整标准代码：门类为字母(A-T)，大类为字母+2位数字，中类为字母+3位，小类为字母+4位';
COMMENT ON COLUMN industry_tags.level IS '层级：1=门类 2=大类 3=中类 4=小类';
COMMENT ON COLUMN industry_tags.parent_id IS '父节点 id；门类为 NULL';
COMMENT ON COLUMN group_invitations.status IS '0: 待处理, 1: 已查看, 2: 已接受, 3: 已拒绝, 4: 已过期';
COMMENT ON COLUMN group_invitations.level IS '团队在集团中的等级：1-最高级，2-次级，3-次次级...';

-- ============================================
-- 地址与场所表
-- ============================================

-- 地址表
CREATE TABLE addresses (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(36) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    nation                VARCHAR(255),
    province              VARCHAR(255),
    city                  VARCHAR(255),
    district              VARCHAR(255),
    town                  VARCHAR(255),
    village               VARCHAR(255),
    street                VARCHAR(255),
    building              VARCHAR(255),
    unit                  VARCHAR(255),
    portal_number         VARCHAR(255),
    postal_code           VARCHAR(20) DEFAULT '0',
    category              INTEGER DEFAULT 0,
    created_at            TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 场所表
CREATE TABLE places (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(36) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    name                  VARCHAR(255) NOT NULL,
    nickname              VARCHAR(255),
    description           TEXT,
    icon                  VARCHAR(255) DEFAULT 'bootstrap-icons/bank.svg',
    occupant_user_id      INTEGER,
    owner_user_id         INTEGER,
    level                 INTEGER DEFAULT 0,
    category              INTEGER DEFAULT 0,
    is_public             BOOLEAN DEFAULT true,
    is_government         BOOLEAN DEFAULT false,
    user_id               INTEGER,
    created_at            TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- ============================================
-- 关系映射表
-- ============================================

-- 家庭成员表
CREATE TABLE family_members (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(255) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    family_id             INTEGER REFERENCES families(id),
    user_id               INTEGER REFERENCES users(id),
    role                  INTEGER DEFAULT 0,
    is_adult              BOOLEAN DEFAULT true,
    nick_name             VARCHAR(255) DEFAULT ':P',
    is_adopted            BOOLEAN DEFAULT false,
    birthday              TIMESTAMPTZ,
    death_date            TIMESTAMPTZ,
    order_of_seniority    INTEGER DEFAULT 0,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

COMMENT ON TABLE family_members IS '家庭成员表';
COMMENT ON COLUMN family_members.role IS '0-秘密, 1-男主人, 2-女主人, 3-女儿, 4-儿子, 5-宠物';
COMMENT ON COLUMN family_members.is_adopted IS '是否被领养';
COMMENT ON COLUMN family_members.order_of_seniority IS '家中排行老几，孩子的年长先后顺序，1、2、3...，0表示未知';

-- 用户默认家庭表
CREATE TABLE user_default_families (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    user_id               INTEGER,
    family_id             INTEGER,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 用户默认团队表
CREATE TABLE user_default_teams (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    user_id               INTEGER REFERENCES users(id),
    team_id               INTEGER REFERENCES teams(id),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 用户场所关联表
CREATE TABLE user_place (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    user_id               INTEGER,
    place_id              INTEGER,
    created_at            TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP
);

-- 用户默认场所表
CREATE TABLE user_default_place (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    user_id               INTEGER,
    place_id              INTEGER,
    created_at            TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP
);

-- 用户地址关联表
CREATE TABLE user_address (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    user_id               INTEGER REFERENCES users(id),
    address_id            INTEGER REFERENCES addresses(id),
    created_at            TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP
);

-- 用户默认地址表
CREATE TABLE user_default_address (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    user_id               INTEGER REFERENCES users(id),
    address_id            INTEGER REFERENCES addresses(id),
    created_at            TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP
);

-- 场所地址关联表
CREATE TABLE place_addresses (
    place_id              INTEGER REFERENCES places(id),
    address_id            INTEGER REFERENCES addresses(id),
    PRIMARY KEY (place_id, address_id)
);

-- ============================================
-- 会话与认证表
-- ============================================

-- 会话表
CREATE TABLE sessions (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    email                 VARCHAR(255),
    user_id               INTEGER REFERENCES users(id),
    gender                INTEGER,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 最近查询表
CREATE TABLE last_queries (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    user_id               INTEGER REFERENCES users(id),
    path                  VARCHAR(255),
    query                 VARCHAR(255),
    query_at              TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- ============================================
-- 目标与项目表
-- ============================================

-- 目标表
CREATE TABLE objectives (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    title                 VARCHAR(64) NOT NULL,
    body                  TEXT,
    user_id               INTEGER NOT NULL,
    class                 INTEGER NOT NULL,
    family_id             INTEGER DEFAULT 0,
    team_id               INTEGER NOT NULL DEFAULT 2,
    cover                 VARCHAR(64),
    is_private            BOOLEAN DEFAULT false,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    edit_at               TIMESTAMPTZ
);

-- 项目表
CREATE TABLE projects (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    title                 VARCHAR(64) NOT NULL,
    body                  TEXT,
    objective_id          INTEGER,
    user_id               INTEGER,
    class                 INTEGER,
    family_id             INTEGER NOT NULL DEFAULT 0,
    team_id               INTEGER NOT NULL DEFAULT 2,
    cover                 VARCHAR(64) DEFAULT 'default-pr-cover',
    is_private            BOOLEAN DEFAULT false,
    status                INTEGER DEFAULT 0,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    edit_at               TIMESTAMPTZ
);

-- 项目批准表
CREATE TABLE project_approved (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    user_id               INTEGER NOT NULL,
    approve_user_id       INTEGER NOT NULL,
    project_id            INTEGER NOT NULL,
    objective_id          INTEGER NOT NULL,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 项目邀请团队表
CREATE TABLE project_invited_teams (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    project_id            INTEGER REFERENCES projects(id),
    team_id               INTEGER REFERENCES teams(id),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 目标邀请团队表
CREATE TABLE objective_invited_teams (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    objective_id          INTEGER REFERENCES objectives(id),
    team_id               INTEGER REFERENCES teams(id),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 项目场所关联表
CREATE TABLE project_place (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    project_id            INTEGER,
    place_id              INTEGER,
    user_id               INTEGER,
    created_at            TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP
);

-- 项目预约表
CREATE TABLE project_appointments (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    project_id            INTEGER NOT NULL,
    note                  VARCHAR(255),
    start_time            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    end_time              TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP + INTERVAL '1 hour',
    place_id              INTEGER NOT NULL DEFAULT 0,
    payer_user_id         INTEGER NOT NULL DEFAULT 0,
    payer_team_id         INTEGER NOT NULL DEFAULT 0,
    payer_family_id       INTEGER NOT NULL DEFAULT 0,
    payee_user_id         INTEGER NOT NULL DEFAULT 0,
    payee_team_id         INTEGER NOT NULL DEFAULT 0,
    payee_family_id       INTEGER NOT NULL DEFAULT 0,
    care_team_id          INTEGER NOT NULL DEFAULT 0,
    verifier_user_id      INTEGER NOT NULL DEFAULT 0,
    verifier_family_id    INTEGER NOT NULL DEFAULT 0,
    verifier_team_id      INTEGER NOT NULL DEFAULT 0,
    status                SMALLINT NOT NULL DEFAULT 0,
    confirmed_at          TIMESTAMPTZ,
    rejected_at           TIMESTAMPTZ,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- ============================================
-- 帖子与讨论表
-- ============================================

-- 帖子表
CREATE TABLE posts (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    body                  TEXT,
    user_id               INTEGER REFERENCES users(id),
    thread_id             INTEGER,
    attitude              BOOLEAN,
    family_id             INTEGER DEFAULT 0,
    team_id               INTEGER NOT NULL DEFAULT 2,
    is_private            BOOLEAN DEFAULT false,
    class                 INTEGER DEFAULT 1,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    edit_at               TIMESTAMPTZ
);

-- 主题表
CREATE TABLE threads (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    title                 VARCHAR(64),
    body                  TEXT,
    user_id               INTEGER REFERENCES users(id),
    project_id            INTEGER REFERENCES projects(id),
    post_id               INTEGER,
    class                 INTEGER DEFAULT 10,
    family_id             INTEGER DEFAULT 0,
    team_id               INTEGER NOT NULL DEFAULT 2,
    type                  INTEGER DEFAULT 0,
    category              INTEGER DEFAULT 0,
    is_private            BOOLEAN DEFAULT false,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    edit_at               TIMESTAMPTZ
);

-- 草稿帖子表
CREATE TABLE draft_posts (
    id                    SERIAL PRIMARY KEY,
    body                  TEXT,
    user_id               INTEGER,
    thread_id             INTEGER,
    attitude              BOOLEAN,
    class                 INTEGER DEFAULT 0,
    team_id               INTEGER NOT NULL DEFAULT 2,
    is_private            BOOLEAN DEFAULT false,
    family_id             INTEGER DEFAULT 0,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 草稿主题表
CREATE TABLE draft_threads (
    id                    SERIAL PRIMARY KEY,
    user_id               INTEGER NOT NULL,
    type                  INTEGER DEFAULT 0,
    project_id            INTEGER NOT NULL,
    title                 VARCHAR(64),
    body                  TEXT,
    class                 INTEGER DEFAULT 0,
    status                INTEGER DEFAULT 0,
    post_id               INTEGER DEFAULT 0,
    team_id               INTEGER NOT NULL DEFAULT 2,
    is_private            BOOLEAN DEFAULT false,
    family_id             INTEGER DEFAULT 0,
    category              INTEGER DEFAULT 0,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 阅读记录表
CREATE TABLE reads (
    id                    SERIAL PRIMARY KEY,
    user_id               INTEGER,
    thread_id             INTEGER REFERENCES threads(id),
    read_at               TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 主题批准表
CREATE TABLE thread_approved (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    project_id            INTEGER NOT NULL REFERENCES projects(id),
    thread_id             INTEGER NOT NULL REFERENCES threads(id),
    user_id               INTEGER NOT NULL REFERENCES users(id),
    created_at            TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP
);

-- ============================================
-- 邀请与通知表
-- ============================================

-- 邀请表
CREATE TABLE invitations (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    team_id               INTEGER REFERENCES teams(id),
    invite_email          VARCHAR(255),
    role                  INTEGER,
    invite_word           TEXT,
    status                INTEGER,
    author_user_id        INTEGER,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 邀请回复表
CREATE TABLE invitation_replies (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(50) NOT NULL DEFAULT gen_random_uuid(),
    invitation_id         INTEGER,
    user_id               INTEGER,
    reply_word            TEXT NOT NULL,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 接受对象表
CREATE TABLE accept_objects (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    object_type           INTEGER DEFAULT 0,
    object_id             INTEGER,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 接受通知表
CREATE TABLE accept_notifications (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    from_user_id          INTEGER REFERENCES users(id),
    to_user_id            INTEGER REFERENCES users(id),
    title                 VARCHAR(64),
    content               TEXT,
    accept_object_id      INTEGER REFERENCES accept_objects(id),
    class                 INTEGER DEFAULT 0,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 接受记录表
CREATE TABLE acceptances (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    accept_object_id      INTEGER,
    x_accept              BOOLEAN DEFAULT false,
    x_user_id             INTEGER,
    x_accepted_at         TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    y_accept              BOOLEAN DEFAULT false,
    y_user_id             INTEGER DEFAULT 0,
    y_accepted_at         TIMESTAMPTZ
);

-- 新通知计数表
CREATE TABLE new_notification_counts (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    user_id               INTEGER,
    count                 INTEGER DEFAULT 0
);

-- ============================================
-- 成员管理表
-- ============================================

-- 家庭成员声明表
CREATE TABLE family_member_sign_ins (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(255) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    family_id             INTEGER,
    user_id               INTEGER,
    role                  INTEGER DEFAULT 0,
    is_adult              BOOLEAN DEFAULT true,
    title                 VARCHAR(255),
    content               TEXT,
    place_id              INTEGER DEFAULT 0,
    status                INTEGER DEFAULT 0,
    is_adopted            BOOLEAN DEFAULT false,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    author_user_id        INTEGER
);

-- 家庭成员签到回复表
CREATE TABLE family_member_sign_in_replies (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(255) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    sign_in_id            INTEGER,
    user_id               INTEGER,
    is_confirm            BOOLEAN DEFAULT false,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 家庭成员签出表
CREATE TABLE family_member_sign_outs (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(255) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    family_id             INTEGER,
    user_id               INTEGER,
    role                  INTEGER DEFAULT 0,
    is_adult              BOOLEAN DEFAULT true,
    title                 VARCHAR(255),
    content               TEXT,
    place_id              INTEGER DEFAULT 0,
    status                INTEGER DEFAULT 0,
    is_adopted            BOOLEAN DEFAULT false,
    author_user_id        INTEGER,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 团队成员角色通知表
CREATE TABLE team_member_role_notices (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    team_id               INTEGER REFERENCES teams(id),
    ceo_id                INTEGER REFERENCES users(id),
    member_id             INTEGER,
    member_current_role   INTEGER,
    new_role              INTEGER,
    title                 VARCHAR(64),
    content               TEXT,
    status                INTEGER,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 团队成员辞职表
CREATE TABLE team_member_resignations (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(36) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    team_id               INTEGER,
    ceo_user_id           INTEGER,
    core_member_user_id   INTEGER,
    member_id             INTEGER,
    member_user_id        INTEGER,
    member_current_role   INTEGER,
    title                 VARCHAR(255),
    content               TEXT,
    status                SMALLINT,
    created_at            TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 成员申请表
CREATE TABLE member_applications (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(36) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    team_id               INTEGER,
    user_id               INTEGER,
    content               TEXT,
    status                SMALLINT NOT NULL DEFAULT 0,
    created_at            TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 成员申请回复表
CREATE TABLE member_application_replies (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(36) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    member_application_id INTEGER,
    team_id               INTEGER,
    user_id               INTEGER,
    reply_content         VARCHAR(255),
    status                SMALLINT NOT NULL DEFAULT 0,
    created_at            TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- ============================================
-- 物资管理表
-- ============================================

-- 物资表
CREATE TABLE goods (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    recorder_user_id      INTEGER,
    name                  VARCHAR(255),
    nickname              VARCHAR(255),
    designer              VARCHAR(255),
    describe              TEXT,
    price                 FLOAT,
    applicability         VARCHAR(255),
    category              INTEGER,
    specification         VARCHAR(255),
    brand_name            VARCHAR(255),
    model                 VARCHAR(255),
    weight                FLOAT,
    dimensions            VARCHAR(255),
    material              VARCHAR(255),
    size                  VARCHAR(255),
    color                 VARCHAR(255),
    network_connection_type VARCHAR(255),
    features              INTEGER,
    serial_number         VARCHAR(255),
    physical_state        INTEGER DEFAULT 0,
    operational_state     INTEGER DEFAULT 0,
    origin                VARCHAR(255),
    manufacturer          VARCHAR(255),
    manufacturer_url      VARCHAR(255),
    engine_type           VARCHAR(255),
    purchase_url          VARCHAR(255),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 团队物资表
CREATE TABLE goods_teams (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    team_id               INTEGER,
    goods_id              INTEGER,
    availability          INTEGER DEFAULT 0,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 用户物资表
CREATE TABLE goods_users (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    user_id               INTEGER,
    goods_id              INTEGER,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 家庭物资表
CREATE TABLE goods_families (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    family_id             INTEGER,
    goods_id              INTEGER,
    availability          INTEGER DEFAULT 0,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 项目物资表
CREATE TABLE goods_projects (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    project_id            INTEGER NOT NULL REFERENCES projects(id),
    responsible_user_id   INTEGER NOT NULL REFERENCES users(id),
    goods_id              INTEGER NOT NULL REFERENCES goods(id),
    provider_type         INTEGER NOT NULL DEFAULT 1,
    expected_usage        TEXT,
    quantity              INTEGER NOT NULL DEFAULT 1,
    category              INTEGER NOT NULL DEFAULT 1,
    status                INTEGER NOT NULL DEFAULT 0,
    notes                 TEXT,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    deleted_at            TIMESTAMPTZ
);

-- 项目物资准备状态表
CREATE TABLE goods_project_readiness (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    project_id            INTEGER NOT NULL,
    is_ready              BOOLEAN NOT NULL DEFAULT FALSE,
    user_id               INTEGER NOT NULL,
    notes                 TEXT,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ
);

-- ============================================
-- 技能与法力表
-- ============================================

-- 技能表
CREATE TABLE skills (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    user_id               INTEGER REFERENCES users(id),
    name                  VARCHAR(255) NOT NULL,
    nickname              VARCHAR(255),
    description           TEXT NOT NULL,
    strength_level        INTEGER NOT NULL DEFAULT 3,
    difficulty_level      INTEGER NOT NULL DEFAULT 3,
    category              INTEGER NOT NULL DEFAULT 2,
    level                 INTEGER NOT NULL DEFAULT 1,
    review_status         INTEGER NOT NULL DEFAULT 3 CHECK (review_status BETWEEN 1 AND 4),
    review_reason         TEXT NOT NULL DEFAULT '',
    reviewed_by           INTEGER REFERENCES users(id),
    reviewed_at           TIMESTAMPTZ,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    deleted_at            TIMESTAMPTZ
);

-- 用户技能记录表
CREATE TABLE skill_users (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    skill_id              INTEGER REFERENCES skills(id),
    user_id               INTEGER REFERENCES users(id),
    level                 INTEGER NOT NULL CHECK (level >= 1 AND level <= 9),
    status                INTEGER NOT NULL DEFAULT 2,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    deleted_at            TIMESTAMPTZ
);

-- 团队技能记录表
CREATE TABLE skill_teams (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    skill_id              INTEGER REFERENCES skills(id),
    team_id               INTEGER REFERENCES teams(id),
    level                 INTEGER NOT NULL CHECK (level >= 1 AND level <= 9),
    status                INTEGER NOT NULL DEFAULT 2,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    deleted_at            TIMESTAMPTZ
);

-- 法力表
CREATE TABLE magics (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    user_id               INTEGER REFERENCES users(id),
    name                  VARCHAR(255) NOT NULL,
    nickname              VARCHAR(255),
    description           TEXT NOT NULL,
    intelligence_level    INTEGER NOT NULL DEFAULT 3,
    difficulty_level      INTEGER NOT NULL DEFAULT 3,
    category              INTEGER NOT NULL DEFAULT 1,
    level                 INTEGER NOT NULL DEFAULT 1,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    deleted_at            TIMESTAMPTZ
);

-- 用户法力记录表
CREATE TABLE magic_users (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    magic_id              INTEGER REFERENCES magics(id),
    user_id               INTEGER REFERENCES users(id),
    level                 INTEGER NOT NULL CHECK (level >= 1 AND level <= 9),
    status                INTEGER NOT NULL DEFAULT 1,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    deleted_at            TIMESTAMPTZ
);

-- 团队法力记录表
CREATE TABLE magic_teams (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    magic_id              INTEGER REFERENCES magics(id),
    team_id               INTEGER REFERENCES teams(id),
    level                 INTEGER NOT NULL CHECK (level >= 1 AND level <= 9),
    status                INTEGER NOT NULL DEFAULT 1,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    deleted_at            TIMESTAMPTZ
);

-- ============================================
-- 手工艺表
-- ============================================

-- 茶订单表
CREATE TABLE tea_orders (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    objective_id          INTEGER NOT NULL REFERENCES objectives(id),
    project_id            INTEGER NOT NULL REFERENCES projects(id),
    user_id               INTEGER REFERENCES users(id), -- 茶围管理团队成员，选择入围操作者
    status                VARCHAR(64) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'active', 'pause', 'completed', 'cancelled')),
    verify_team_id        INTEGER REFERENCES teams(id),
    payer_team_id         INTEGER REFERENCES teams(id),
    payee_team_id         INTEGER REFERENCES teams(id),
    care_team_id          INTEGER REFERENCES teams(id),
    service_mode           VARCHAR(32) NOT NULL DEFAULT 'customer_delivers' CHECK (service_mode IN ('customer_delivers', 'provider_visits', 'third_party_venue', 'mobile')),
    tea_topic             VARCHAR(64) NOT NULL DEFAULT '-',
    is_approved           BOOLEAN NOT NULL DEFAULT FALSE,
    approver_user_id      INTEGER REFERENCES users(id),
    approval_rejection_reason TEXT NOT NULL DEFAULT '-',
    approved_at            TIMESTAMPTZ,
    final_score             INTEGER,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    deleted_at            TIMESTAMPTZ
);

-- 部分唯一索引：同一茶围下同一茶台最多只能有一条未完成的茶订单（pending/active/pause）
CREATE UNIQUE INDEX idx_tea_orders_unique_active
    ON tea_orders(project_id, objective_id)
    WHERE deleted_at IS NULL AND status IN ('pending', 'active', 'pause');

-- 见证日志表
CREATE TABLE witness_logs (
    id            SERIAL PRIMARY KEY,
    uuid          VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    tea_order_id  INTEGER NOT NULL REFERENCES tea_orders(id),
    action        VARCHAR(16) NOT NULL CHECK (action IN ('审批', '暂停', '恢复', '终止')),
    reason        TEXT NOT NULL,
    witness_id    INTEGER NOT NULL REFERENCES users(id),
    evidence_id   INTEGER DEFAULT 0,
    witness_at    TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);


-- 手工艺表
CREATE TABLE handicrafts (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    tea_order_id          INTEGER REFERENCES tea_orders(id),
    recorder_user_id      INTEGER REFERENCES users(id),
    name                  VARCHAR(255) NOT NULL,
    nickname              VARCHAR(255),
    description           TEXT NOT NULL,
    project_id            INTEGER REFERENCES projects(id),
    place_id              INTEGER REFERENCES places(id),
    venue_role            VARCHAR(32) NOT NULL DEFAULT 'provider_site' CHECK (venue_role IN ('provider_site', 'payer_site', 'third_party', 'mobile')),
    initiator_id          INTEGER REFERENCES users(id),
    owner_id              INTEGER REFERENCES users(id),
    type                  INTEGER NOT NULL DEFAULT 1,
    category              INTEGER NOT NULL DEFAULT 0,
    status                INTEGER NOT NULL DEFAULT 0,
    skill_difficulty      INTEGER NOT NULL DEFAULT 3,
    magic_difficulty      INTEGER NOT NULL DEFAULT 3,
    task_weight           INTEGER NOT NULL DEFAULT 100 CHECK (task_weight >= 1 AND task_weight <= 10000),
    contributor_count     INTEGER DEFAULT 0,
    final_score            INTEGER,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    deleted_at            TIMESTAMPTZ
);
-- 手工艺评分表
CREATE TABLE handicraft_ratings (
    id              SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    handicraft_id   INTEGER NOT NULL REFERENCES handicrafts(id),
    rater_user_id   INTEGER NOT NULL REFERENCES users(id),  -- 评分员ID
    rating_type     VARCHAR(16) NOT NULL DEFAULT 'payer' CHECK (rating_type IN ('payer', 'witness', 'self', 'peer')),
    dimension       VARCHAR(32) NOT NULL DEFAULT 'quality' CHECK (dimension IN ('quality', 'expertise', 'collaboration', 'speed', 'compliance')),
    evidence_id     INTEGER NOT NULL DEFAULT 0,
    target_member_id INTEGER,
    raw_score       INTEGER NOT NULL CHECK (raw_score >= 0 AND raw_score <= 100),
    comment         TEXT,      -- 评分备注（可选）
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(handicraft_id, rater_user_id, rating_type, dimension)  -- 同一来源每个维度只评分一次
);
-- 手工艺协助者表
CREATE TABLE handicraft_contributors (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    handicraft_id         INTEGER REFERENCES handicrafts(id),
    user_id               INTEGER REFERENCES users(id),
    contribution_rate     INTEGER DEFAULT 50,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at            TIMESTAMPTZ
);

-- 手工艺技能关联表
CREATE TABLE handicraft_skills (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    handicraft_id         INTEGER REFERENCES handicrafts(id),
    skill_id              INTEGER REFERENCES skills(id),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    deleted_at            TIMESTAMPTZ
);

-- 手工艺法力关联表
CREATE TABLE handicraft_magics (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    handicraft_id         INTEGER REFERENCES handicrafts(id),
    magic_id              INTEGER REFERENCES magics(id),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    deleted_at            TIMESTAMPTZ
);

-- 开工仪式表
CREATE TABLE inaugurations (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    handicraft_id         INTEGER REFERENCES handicrafts(id),
    name                  VARCHAR(255) NOT NULL,
    description           TEXT,
    recorder_user_id      INTEGER REFERENCES users(id),
    evidence_id           INTEGER DEFAULT 0,
    status                INTEGER NOT NULL DEFAULT 0,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 过程记录表
CREATE TABLE process_records (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    handicraft_id         INTEGER REFERENCES handicrafts(id),
    name                  VARCHAR(255) NOT NULL,
    description           TEXT,
    recorder_user_id      INTEGER REFERENCES users(id),
    evidence_id           INTEGER DEFAULT 0,
    status                INTEGER NOT NULL DEFAULT 0,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    deleted_at            TIMESTAMPTZ
);

-- 结束仪式表
CREATE TABLE endings (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    handicraft_id         INTEGER REFERENCES handicrafts(id),
    name                  VARCHAR(255) NOT NULL,
    description           TEXT,
    recorder_user_id      INTEGER REFERENCES users(id),
    evidence_id           INTEGER DEFAULT 0,
    status                INTEGER NOT NULL DEFAULT 0,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- ============================================
-- 凭据表
-- ============================================

-- 凭据主表
CREATE TABLE evidences (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(36) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    description           TEXT,
    recorder_user_id      INTEGER NOT NULL REFERENCES users(id),
    note                  TEXT,
    category              INTEGER NOT NULL DEFAULT 0,
    path                  VARCHAR(500),
    original_url          VARCHAR(500),
    filename              VARCHAR(255),
    mime_type             VARCHAR(100),
    file_size             BIGINT NOT NULL DEFAULT 0,
    file_hash             VARCHAR(64),
    width                 INTEGER DEFAULT 0,
    height                INTEGER DEFAULT 0,
    duration              INTEGER DEFAULT 0,
    visibility            INTEGER NOT NULL DEFAULT 0,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    deleted_at            TIMESTAMPTZ
);

-- 手工艺凭据关联表
CREATE TABLE handicraft_evidences (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(36) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    handicraft_id         INTEGER NOT NULL REFERENCES handicrafts(id),
    evidence_id           INTEGER NOT NULL REFERENCES evidences(id),
    note                  TEXT,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    deleted_at            TIMESTAMPTZ
);

-- ============================================
-- 环境与安全表
-- ============================================

-- 环境表
CREATE TABLE environments (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    name                  VARCHAR(255),
    summary               TEXT,
    user_id               INTEGER REFERENCES users(id),
    temperature           INTEGER,
    humidity              INTEGER,
    pm25                  INTEGER,
    noise                 INTEGER,
    light                 INTEGER,
    wind                  INTEGER,
    flow                  INTEGER,
    rain                  INTEGER,
    pressure              INTEGER,
    smoke                 INTEGER,
    dust                  INTEGER,
    odor                  INTEGER,
    visibility            INTEGER,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 隐患表
CREATE TABLE hazards (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    user_id               INTEGER REFERENCES users(id),
    name                  VARCHAR(255) NOT NULL,
    nickname              VARCHAR(255),
    keywords              VARCHAR(255),
    description           TEXT,
    source                VARCHAR(255),
    severity              INTEGER NOT NULL DEFAULT 1,
    category              INTEGER NOT NULL DEFAULT 1,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 风险表
CREATE TABLE risks (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    user_id               INTEGER REFERENCES users(id),
    name                  VARCHAR(255) NOT NULL,
    nickname              VARCHAR(255),
    keywords              VARCHAR(255),
    description           TEXT,
    source                VARCHAR(255),
    severity              INTEGER NOT NULL DEFAULT 1,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 安全措施表
CREATE TABLE safety_measures (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    hazard_id             INTEGER REFERENCES hazards(id),
    user_id               INTEGER REFERENCES users(id),
    title                 VARCHAR(255) NOT NULL,
    description           TEXT,
    priority              INTEGER NOT NULL DEFAULT 3,
    status                INTEGER NOT NULL DEFAULT 1,
    planned_date          TIMESTAMPTZ,
    completed_date        TIMESTAMPTZ,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 安全防护表
CREATE TABLE safety_protections (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    risk_id               INTEGER REFERENCES risks(id),
    user_id               INTEGER REFERENCES users(id),
    title                 VARCHAR(255) NOT NULL,
    description           TEXT,
    type                  INTEGER NOT NULL DEFAULT 1,
    priority              INTEGER NOT NULL DEFAULT 3,
    status                INTEGER NOT NULL DEFAULT 1,
    equipment             VARCHAR(255),
    planned_date          TIMESTAMPTZ,
    completed_date        TIMESTAMPTZ,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- ============================================
-- 看看(检查)相关表
-- ============================================

-- 看看主表
CREATE TABLE see_seeks (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    name                  VARCHAR(255) NOT NULL,
    nickname              VARCHAR(255),
    description           TEXT,
    place_id              INTEGER,
    project_id            INTEGER,
    start_time            TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    end_time              TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP + INTERVAL '1 hour',
    payer_user_id         INTEGER,
    payer_team_id         INTEGER,
    payer_family_id       INTEGER,
    payee_user_id         INTEGER,
    payee_team_id         INTEGER,
    payee_family_id       INTEGER,
    verifier_user_id      INTEGER,
    verifier_team_id      INTEGER,
    verifier_family_id    INTEGER,
    category              INTEGER DEFAULT 0,
    status                INTEGER DEFAULT 0,
    step                  INTEGER DEFAULT 1,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 看看环境关联表
CREATE TABLE see_seek_environments (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    see_seek_id           INTEGER REFERENCES see_seeks(id),
    environment_id        INTEGER REFERENCES environments(id),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 看看隐患关联表
CREATE TABLE see_seek_hazards (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    see_seek_id           INTEGER REFERENCES see_seeks(id),
    hazard_id             INTEGER REFERENCES hazards(id),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 看看风险关联表
CREATE TABLE see_seek_risks (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    see_seek_id           INTEGER REFERENCES see_seeks(id),
    risk_id               INTEGER REFERENCES risks(id),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 看看-看表
CREATE TABLE see_seek_looks (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    see_seek_id           INTEGER REFERENCES see_seeks(id),
    classify              INTEGER DEFAULT 0,
    status                INTEGER DEFAULT 0,
    outline               TEXT,
    is_deform             BOOLEAN DEFAULT false,
    skin                  TEXT,
    is_graze              BOOLEAN DEFAULT false,
    color                 VARCHAR(255),
    is_change             BOOLEAN DEFAULT false,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 看看-听表
CREATE TABLE see_seek_listens (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    see_seek_id           INTEGER REFERENCES see_seeks(id),
    classify              INTEGER DEFAULT 0,
    status                INTEGER DEFAULT 0,
    sound                 TEXT,
    is_abnormal           BOOLEAN DEFAULT false,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 看看-闻表
CREATE TABLE see_seek_smells (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    see_seek_id           INTEGER REFERENCES see_seeks(id),
    classify              INTEGER DEFAULT 0,
    status                INTEGER DEFAULT 0,
    odour                 TEXT,
    is_foul_odour         BOOLEAN DEFAULT false,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 看看-摸表
CREATE TABLE see_seek_touches (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    see_seek_id           INTEGER REFERENCES see_seeks(id),
    classify              INTEGER DEFAULT 0,
    status                INTEGER DEFAULT 0,
    temperature           VARCHAR(255),
    is_fever              BOOLEAN DEFAULT false,
    stretch               VARCHAR(255),
    is_stiff              BOOLEAN DEFAULT false,
    shake                 VARCHAR(255),
    is_shake              BOOLEAN DEFAULT false,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 看看检查报告表
CREATE TABLE see_seek_examination_reports (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    see_seek_id           INTEGER REFERENCES see_seeks(id),
    classify              INTEGER DEFAULT 1,
    status                INTEGER DEFAULT 0,
    name                  VARCHAR(255),
    nickname              VARCHAR(255),
    description           TEXT,
    sample_type           VARCHAR(255),
    sample_order          VARCHAR(255),
    instrument_goods_id   INTEGER,
    report_title          VARCHAR(255),
    report_content        TEXT,
    master_user_id        INTEGER,
    reviewer_user_id      INTEGER,
    report_date           TIMESTAMPTZ,
    attachment            TEXT,
    tags                  VARCHAR(255),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 看看检查项目表
CREATE TABLE see_seek_examination_items (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    classify              INTEGER DEFAULT 1,
    see_seek_examination_report_id INTEGER REFERENCES see_seek_examination_reports(id),
    item_code             VARCHAR(50),
    item_name             VARCHAR(255) NOT NULL,
    result                TEXT,
    result_unit           VARCHAR(50),
    reference_min         DECIMAL(10,4),
    reference_max         DECIMAL(10,4),
    remark                TEXT,
    abnormal_flag         BOOLEAN DEFAULT false,
    method                VARCHAR(255),
    operator              VARCHAR(255),
    status                INTEGER DEFAULT 0,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 看看凭据关联表
CREATE TABLE see_seek_look_evidences (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(36) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    see_seek_id           INTEGER NOT NULL REFERENCES see_seeks(id),
    evidence_id           INTEGER NOT NULL REFERENCES evidences(id),
    note                  TEXT,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    deleted_at            TIMESTAMPTZ
);

-- ============================================
-- 消息系统表
-- ============================================

-- 消息盒子表
CREATE TABLE message_boxes (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    type                  INTEGER NOT NULL, -- 1:家庭, 2:团队
    object_id             INTEGER NOT NULL, -- 家庭id或团队id
    count                 INTEGER DEFAULT 0,
    max_count             INTEGER DEFAULT 199,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    deleted_at            TIMESTAMPTZ
);

-- 消息表
CREATE TABLE messages (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    message_box_id        INTEGER NOT NULL REFERENCES message_boxes(id),
    sender_type           INTEGER NOT NULL, -- 发送身份类型：1:家庭成员, 2:团队成员
    sender_object_id      INTEGER NOT NULL, -- 发送者id
    receiver_type         INTEGER NOT NULL DEFAULT 0, -- 0:全体, 1:成员
    receiver_id           INTEGER DEFAULT 0, -- 接收者id
    content               TEXT NOT NULL,
    is_read               BOOLEAN DEFAULT false,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    deleted_at            TIMESTAMPTZ
);

-- 消息盒子相关索引
-- 普通索引（用于查询优化）
CREATE INDEX idx_message_boxes_type_object ON message_boxes(type, object_id);
CREATE INDEX idx_message_boxes_deleted_at ON message_boxes(deleted_at);
CREATE INDEX idx_message_boxes_uuid ON message_boxes(uuid);

-- 唯一约束索引（防止重复记录）
-- 注意：部分唯一索引仅对未删除的记录生效（WHERE deleted_at IS NULL）
-- 这确保同一(type, object_id)组合只能有一条活跃记录
-- 在执行此约束前，需要先运行 fix_duplicate_message_boxes.sql 清理现有重复数据
CREATE UNIQUE INDEX IF NOT EXISTS unique_message_box_type_object
ON message_boxes (type, object_id)
WHERE deleted_at IS NULL;

-- 消息相关索引
CREATE INDEX idx_messages_message_box_id ON messages(message_box_id);
CREATE INDEX idx_messages_sender ON messages(sender_type, sender_object_id);
CREATE INDEX idx_messages_receiver ON messages(receiver_type, receiver_id);
CREATE INDEX idx_messages_is_read ON messages(is_read);
CREATE INDEX idx_messages_created_at ON messages(created_at);
CREATE INDEX idx_messages_deleted_at ON messages(deleted_at);
CREATE INDEX idx_messages_uuid ON messages(uuid);

-- ============================================
-- 其他功能表
-- ============================================

-- 脑火(头脑风暴)表
CREATE TABLE brain_fires (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    project_id            INTEGER NOT NULL,
    start_time            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    end_time              TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP + INTERVAL '1 hour',
    environment_id        INTEGER,
    title                 VARCHAR(255) NOT NULL,
    inference             TEXT,
    diagnose              TEXT,
    judgement             TEXT,
    payer_user_id         INTEGER,
    payer_team_id         INTEGER,
    payer_family_id       INTEGER,
    payee_user_id         INTEGER,
    payee_team_id         INTEGER,
    payee_family_id       INTEGER,
    verifier_user_id      INTEGER,
    verifier_family_id    INTEGER,
    verifier_team_id      INTEGER,
    status                INTEGER DEFAULT 1,
    brain_fire_class      INTEGER DEFAULT 1,
    brain_fire_type       INTEGER DEFAULT 1,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 建议表
CREATE TABLE suggestions (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    user_id               INTEGER NOT NULL,
    project_id            INTEGER NOT NULL,
    resolution            BOOLEAN NOT NULL DEFAULT false,
    body                  TEXT NOT NULL,
    category              INTEGER DEFAULT 0,
    status                INTEGER DEFAULT 0,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ
);

-- 足迹表
CREATE TABLE footprints (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    user_id               INTEGER,
    team_id               INTEGER,
    team_name             VARCHAR(255),
    team_type             SMALLINT,
    content               TEXT,
    content_id            INTEGER,
    created_at            TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP
);

-- 警示词表

-- ============================================
-- 团队服务项目表（团队的"可承诺能力"）
-- 分层语义：服务项目=可承诺能力，技能=能力依据，茶围目标=需求上下文，茶订单=经确认的履约合同。
-- ============================================

-- 团队服务项目表
CREATE TABLE team_service_offerings (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    team_id               INTEGER NOT NULL REFERENCES teams(id),
    name                  VARCHAR(255) NOT NULL,
    summary               VARCHAR(500),
    description           TEXT,
    target_problem        TEXT,
    deliverables          TEXT,
    requirements          TEXT,
    estimated_minutes     INTEGER CHECK (estimated_minutes IS NULL OR estimated_minutes >= 0),
    price_milligrams      BIGINT NOT NULL DEFAULT 0 CHECK (price_milligrams >= 0),
    status                INTEGER NOT NULL DEFAULT 0,
    availability          INTEGER NOT NULL DEFAULT 0,
    current_version_id    INTEGER,
    approved_by           INTEGER REFERENCES users(id),
    approved_at           TIMESTAMPTZ,
    recorder_user_id      INTEGER NOT NULL REFERENCES users(id),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            TIMESTAMPTZ,
    published_at          TIMESTAMPTZ,
    unpublished_at        TIMESTAMPTZ,
    retired_at            TIMESTAMPTZ,
    deleted_at            TIMESTAMPTZ
);

-- 团队服务项目版本表
-- 上架即锁定一个不可变快照；后续修改生成新版本，历史茶订单始终显示下单时锁定的旧版本。
-- 版本号采用语义化三位：major.minor.patch
--   major: CEO 变动时递增
--   minor: 核心成员(CTO/CMO/CFO)变动时递增
--   patch: 普通成员(品茶师)变动时递增
CREATE TABLE team_service_offering_versions (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    service_offering_id   INTEGER NOT NULL REFERENCES team_service_offerings(id),
    version_major         INTEGER NOT NULL DEFAULT 1,
    version_minor         INTEGER NOT NULL DEFAULT 0,
    version_patch         INTEGER NOT NULL DEFAULT 0,
    name                  VARCHAR(255) NOT NULL,
    summary               VARCHAR(500),
    description           TEXT,
    target_problem        TEXT,
    deliverables          TEXT,
    requirements          TEXT,
    estimated_minutes     INTEGER,
    price_milligrams      BIGINT NOT NULL DEFAULT 0 CHECK (price_milligrams >= 0),
    is_current            BOOLEAN NOT NULL DEFAULT FALSE,
    recorder_user_id      INTEGER NOT NULL REFERENCES users(id),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (service_offering_id, version_major, version_minor, version_patch)
);

-- 茶订单锁定服务项目及版本，并快照成交价格，使历史订单不受后续调价影响
ALTER TABLE tea_orders ADD COLUMN IF NOT EXISTS service_offering_id INTEGER REFERENCES team_service_offerings(id);
ALTER TABLE tea_orders ADD COLUMN IF NOT EXISTS service_version_id INTEGER REFERENCES team_service_offering_versions(id);
ALTER TABLE tea_orders ADD COLUMN IF NOT EXISTS agreed_price_milligrams BIGINT;

-- 服务版本技能要求表（服务版本的能力与岗位快照）
-- 与当前服务项目技能关联分开保存，保证版本发布后要求不受后续编辑影响。
CREATE TABLE service_version_skill_requirements (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    service_version_id    INTEGER NOT NULL REFERENCES team_service_offering_versions(id) ON DELETE CASCADE,
    skill_id              INTEGER NOT NULL REFERENCES skills(id),
    team_id               INTEGER NOT NULL REFERENCES teams(id),
    role_name             VARCHAR(128) NOT NULL DEFAULT '-',
    required_level        INTEGER NOT NULL DEFAULT 1 CHECK (required_level >= 1 AND required_level <= 9),
    required_count        INTEGER NOT NULL DEFAULT 1 CHECK (required_count >= 1),
    responsibility_weight INTEGER NOT NULL DEFAULT 100 CHECK (responsibility_weight >= 1 AND responsibility_weight <= 10000),
    is_primary            BOOLEAN NOT NULL DEFAULT FALSE,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (service_version_id, skill_id, role_name)
);

-- 服务项目当前版本外键（与版本表互为引用，故建表后追加）
ALTER TABLE team_service_offerings
    ADD CONSTRAINT fk_tso_current_version
    FOREIGN KEY (current_version_id) REFERENCES team_service_offering_versions(id);

-- 团队服务项目技能关联表（能力依据）
-- 同时记录 team_id，用于约束技能必须属于服务项目的所属团队。
CREATE TABLE team_service_offering_skills (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    service_offering_id   INTEGER NOT NULL REFERENCES team_service_offerings(id) ON DELETE CASCADE,
    skill_id              INTEGER NOT NULL REFERENCES skills(id),
    team_id               INTEGER NOT NULL REFERENCES teams(id),
    required_level        INTEGER NOT NULL DEFAULT 1 CHECK (required_level >= 1 AND required_level <= 9),
    is_primary            BOOLEAN NOT NULL DEFAULT FALSE,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (service_offering_id, skill_id)
);

-- 团队服务项目生命周期事件表
-- 记录提交审核、审核结果、上架、暂停、恢复、下架、废止，以及每次锁定的版本。
CREATE TABLE team_service_offering_events (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    service_offering_id   INTEGER NOT NULL REFERENCES team_service_offerings(id),
    version_id            INTEGER REFERENCES team_service_offering_versions(id),
    from_status           INTEGER,
    to_status             INTEGER NOT NULL,
    action                VARCHAR(32) NOT NULL,
    reason                TEXT NOT NULL DEFAULT '-',
    evidence_id           INTEGER DEFAULT 0,
    operator_user_id      INTEGER NOT NULL REFERENCES users(id),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 同一团队内服务项目不可重名（已软删除的除外）
CREATE UNIQUE INDEX idx_team_service_offerings_team_name
    ON team_service_offerings(team_id, name) WHERE deleted_at IS NULL;

-- 每个服务项目仅允许一个当前版本
CREATE UNIQUE INDEX idx_tsov_current
    ON team_service_offering_versions(service_offering_id) WHERE is_current;

-- 茶订单上场名单快照
-- 记录订单创建时实际参与履约的成员及其当时的技能、团队职务和服务岗位。
CREATE TABLE tea_order_members (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    tea_order_id          INTEGER NOT NULL REFERENCES tea_orders(id) ON DELETE RESTRICT,
    requirement_id        INTEGER REFERENCES service_version_skill_requirements(id),
    team_id               INTEGER NOT NULL REFERENCES teams(id),
    team_member_id        INTEGER NOT NULL REFERENCES team_members(id),
    user_id               INTEGER NOT NULL REFERENCES users(id),
    skill_id              INTEGER NOT NULL REFERENCES skills(id),
    service_role           VARCHAR(128) NOT NULL DEFAULT '-',
    team_role_snapshot     INTEGER NOT NULL DEFAULT 0,
    skill_level_snapshot   INTEGER NOT NULL CHECK (skill_level_snapshot >= 1 AND skill_level_snapshot <= 9),
    responsibility_weight  INTEGER NOT NULL DEFAULT 100 CHECK (responsibility_weight >= 1 AND responsibility_weight <= 10000),
    participation_status   VARCHAR(32) NOT NULL DEFAULT 'assigned' CHECK (participation_status IN ('assigned', 'active', 'completed', 'withdrawn')),
    joined_at              TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    left_at                TIMESTAMPTZ,
    UNIQUE (tea_order_id, team_member_id, requirement_id)
);

-- 订单任务参与者：记录实际承担的岗位、责任和事实贡献，不由团队职务自动推导成绩。
CREATE TABLE handicraft_participants (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    handicraft_id         INTEGER NOT NULL REFERENCES handicrafts(id) ON DELETE RESTRICT,
    tea_order_member_id   INTEGER REFERENCES tea_order_members(id) ON DELETE RESTRICT,
    user_id               INTEGER NOT NULL REFERENCES users(id),
    participation_role    VARCHAR(16) NOT NULL DEFAULT 'assistant' CHECK (participation_role IN ('owner', 'assistant', 'reviewer')),
    responsibility_weight INTEGER NOT NULL DEFAULT 100 CHECK (responsibility_weight >= 1 AND responsibility_weight <= 10000),
    actual_contribution   INTEGER NOT NULL DEFAULT 100 CHECK (actual_contribution >= 0 AND actual_contribution <= 100),
    score                 INTEGER CHECK (score >= 0 AND score <= 100),
    score_reason          TEXT NOT NULL DEFAULT '-',
    participation_status  VARCHAR(16) NOT NULL DEFAULT 'assigned' CHECK (participation_status IN ('assigned', 'active', 'completed', 'withdrawn')),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at            TIMESTAMPTZ
);

-- 订单结算后的个人归因快照。
CREATE TABLE member_order_scores (
    id                    SERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    tea_order_id          INTEGER NOT NULL REFERENCES tea_orders(id) ON DELETE RESTRICT,
    user_id               INTEGER NOT NULL REFERENCES users(id),
    contribution_score    NUMERIC(10,4) NOT NULL DEFAULT 0,
    performance_score     NUMERIC(10,4) NOT NULL DEFAULT 0,
    responsibility_score  NUMERIC(10,4) NOT NULL DEFAULT 0,
    evidence_score        NUMERIC(10,4) NOT NULL DEFAULT 0,
    calculation_version   VARCHAR(32) NOT NULL DEFAULT 'v1',
    calculated_at         TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(tea_order_id, user_id)
);


-- ============================================
-- 索引创建
-- ============================================

-- 技能相关索引
CREATE INDEX idx_skills_category ON skills(category);
CREATE INDEX idx_skills_strength_level ON skills(strength_level);
CREATE INDEX idx_skills_difficulty_level ON skills(difficulty_level);
CREATE INDEX idx_skills_level ON skills(level);
CREATE INDEX idx_skills_review_status ON skills(review_status) WHERE deleted_at IS NULL;
CREATE INDEX idx_skills_deleted_at ON skills(deleted_at);

CREATE INDEX idx_skill_users_user_id ON skill_users(user_id);
CREATE INDEX idx_skill_users_skill_id ON skill_users(skill_id);
CREATE INDEX idx_skill_users_status ON skill_users(status);
CREATE INDEX idx_skill_users_deleted_at ON skill_users(deleted_at);

CREATE INDEX idx_skill_teams_team_id ON skill_teams(team_id);
CREATE INDEX idx_skill_teams_skill_id ON skill_teams(skill_id);
CREATE INDEX idx_skill_teams_status ON skill_teams(status);
CREATE INDEX idx_skill_teams_deleted_at ON skill_teams(deleted_at);

-- 法力相关索引
CREATE INDEX idx_magics_category ON magics(category);
CREATE INDEX idx_magics_intelligence_level ON magics(intelligence_level);
CREATE INDEX idx_magics_difficulty_level ON magics(difficulty_level);
CREATE INDEX idx_magics_level ON magics(level);
CREATE INDEX idx_magics_deleted_at ON magics(deleted_at);

CREATE INDEX idx_magic_users_user_id ON magic_users(user_id);
CREATE INDEX idx_magic_users_magic_id ON magic_users(magic_id);
CREATE INDEX idx_magic_users_status ON magic_users(status);
CREATE INDEX idx_magic_users_deleted_at ON magic_users(deleted_at);

CREATE INDEX idx_magic_teams_team_id ON magic_teams(team_id);
CREATE INDEX idx_magic_teams_magic_id ON magic_teams(magic_id);
CREATE INDEX idx_magic_teams_status ON magic_teams(status);
CREATE INDEX idx_magic_teams_deleted_at ON magic_teams(deleted_at);

-- 手工艺相关索引
CREATE INDEX idx_handicrafts_project_id ON handicrafts(project_id);
CREATE INDEX idx_handicrafts_recorder_user_id ON handicrafts(recorder_user_id);
CREATE INDEX idx_handicrafts_type ON handicrafts(type);
CREATE INDEX idx_handicrafts_category ON handicrafts(category);
CREATE INDEX idx_handicrafts_status ON handicrafts(status);
CREATE INDEX idx_handicrafts_deleted_at ON handicrafts(deleted_at);

CREATE INDEX idx_handicraft_contributors_handicraft_id ON handicraft_contributors(handicraft_id);
CREATE INDEX idx_handicraft_contributors_user_id ON handicraft_contributors(user_id);

CREATE INDEX idx_handicraft_skills_handicraft_id ON handicraft_skills(handicraft_id);
CREATE INDEX idx_handicraft_skills_skill_id ON handicraft_skills(skill_id);

CREATE INDEX idx_handicraft_magics_handicraft_id ON handicraft_magics(handicraft_id);
CREATE INDEX idx_handicraft_magics_magic_id ON handicraft_magics(magic_id);

CREATE INDEX idx_inaugurations_handicraft_id ON inaugurations(handicraft_id);
CREATE INDEX idx_inaugurations_recorder_user_id ON inaugurations(recorder_user_id);

CREATE INDEX idx_process_records_handicraft_id ON process_records(handicraft_id);
CREATE INDEX idx_process_records_recorder_user_id ON process_records(recorder_user_id);
CREATE INDEX idx_process_records_deleted_at ON process_records(deleted_at);

CREATE INDEX idx_endings_handicraft_id ON endings(handicraft_id);
CREATE INDEX idx_endings_recorder_user_id ON endings(recorder_user_id);

-- 凭据相关索引
CREATE INDEX idx_evidences_uuid ON evidences(uuid);
CREATE INDEX idx_evidences_recorder_user_id ON evidences(recorder_user_id);
CREATE INDEX idx_evidences_category ON evidences(category);
CREATE INDEX idx_evidences_visibility ON evidences(visibility);
CREATE INDEX idx_evidences_file_hash ON evidences(file_hash);
CREATE INDEX idx_evidences_deleted_at ON evidences(deleted_at);
CREATE INDEX idx_evidences_created_at ON evidences(created_at);

CREATE INDEX idx_handicraft_evidences_handicraft_id ON handicraft_evidences(handicraft_id);
CREATE INDEX idx_handicraft_evidences_evidence_id ON handicraft_evidences(evidence_id);
CREATE INDEX idx_handicraft_evidences_deleted_at ON handicraft_evidences(deleted_at);

CREATE INDEX idx_see_seek_look_evidences_see_seek_id ON see_seek_look_evidences(see_seek_id);
CREATE INDEX idx_see_seek_look_evidences_evidence_id ON see_seek_look_evidences(evidence_id);
CREATE INDEX idx_see_seek_look_evidences_deleted_at ON see_seek_look_evidences(deleted_at);

-- 物资相关索引
CREATE INDEX idx_goods_projects_project_id ON goods_projects(project_id);
CREATE INDEX idx_goods_projects_goods_id ON goods_projects(goods_id);
CREATE INDEX idx_goods_projects_provider_type ON goods_projects(provider_type);
CREATE INDEX idx_goods_projects_deleted_at ON goods_projects(deleted_at);

CREATE INDEX idx_goods_project_readiness_project_id ON goods_project_readiness(project_id);
CREATE INDEX idx_goods_project_readiness_user_id ON goods_project_readiness(user_id);

-- 安全相关索引
CREATE INDEX idx_safety_measures_hazard_id ON safety_measures(hazard_id);
CREATE INDEX idx_safety_measures_status ON safety_measures(status);

CREATE INDEX idx_safety_protections_risk_id ON safety_protections(risk_id);
CREATE INDEX idx_safety_protections_status ON safety_protections(status);

CREATE INDEX idx_hazards_severity ON hazards(severity);
CREATE INDEX idx_hazards_category ON hazards(category);

-- 看看相关索引
CREATE INDEX idx_see_seeks_project_id ON see_seeks(project_id);
CREATE INDEX idx_see_seeks_status ON see_seeks(status);

CREATE INDEX idx_see_seek_environments_see_seek_id ON see_seek_environments(see_seek_id);
CREATE INDEX idx_see_seek_hazards_see_seek_id ON see_seek_hazards(see_seek_id);
CREATE INDEX idx_see_seek_risks_see_seek_id ON see_seek_risks(see_seek_id);

CREATE INDEX idx_see_seek_looks_see_seek_id ON see_seek_looks(see_seek_id);
CREATE INDEX idx_see_seek_listens_see_seek_id ON see_seek_listens(see_seek_id);
CREATE INDEX idx_see_seek_smells_see_seek_id ON see_seek_smells(see_seek_id);
CREATE INDEX idx_see_seek_touches_see_seek_id ON see_seek_touches(see_seek_id);

CREATE INDEX idx_see_seek_examination_reports_see_seek_id ON see_seek_examination_reports(see_seek_id);
CREATE INDEX idx_see_seek_examination_items_report_id ON see_seek_examination_items(see_seek_examination_report_id);

-- 其他索引
CREATE INDEX idx_brain_fires_project_id ON brain_fires(project_id);
CREATE INDEX idx_brain_fires_status ON brain_fires(status);
CREATE INDEX idx_brain_fires_start_time ON brain_fires(start_time);

CREATE INDEX idx_suggestions_project_id ON suggestions(project_id);
CREATE INDEX idx_suggestions_user_id ON suggestions(user_id);
CREATE INDEX idx_suggestions_status ON suggestions(status);

-- 见证日志索引
CREATE INDEX idx_witness_logs_tea_order_id ON witness_logs(tea_order_id);
CREATE INDEX idx_witness_logs_witness_id ON witness_logs(witness_id);
CREATE INDEX idx_witness_logs_action ON witness_logs(action);
CREATE INDEX idx_witness_logs_witness_at ON witness_logs(witness_at DESC);

-- 团队服务项目相关索引
CREATE INDEX idx_team_service_offerings_team_id ON team_service_offerings(team_id);
CREATE INDEX idx_team_service_offerings_status ON team_service_offerings(status);
CREATE INDEX idx_team_service_offerings_recorder_user_id ON team_service_offerings(recorder_user_id);
CREATE INDEX idx_team_service_offerings_deleted_at ON team_service_offerings(deleted_at);
CREATE INDEX idx_tso_team_status ON team_service_offerings(team_id, status) WHERE deleted_at IS NULL;

CREATE INDEX idx_tsov_service_offering_id ON team_service_offering_versions(service_offering_id);

-- 服务项目版本成员快照表
-- 记录每个版本创建时团队的成员构成，用于后续版本对比判断成员变动
CREATE TABLE team_service_offering_version_members (
    id                    SERIAL PRIMARY KEY,
    version_id            INTEGER NOT NULL REFERENCES team_service_offering_versions(id) ON DELETE CASCADE,
    user_id               INTEGER NOT NULL REFERENCES users(id),
    role                  INTEGER NOT NULL DEFAULT 0,
    is_ceo                BOOLEAN NOT NULL DEFAULT FALSE,
    is_core               BOOLEAN NOT NULL DEFAULT FALSE,
    is_normal             BOOLEAN NOT NULL DEFAULT FALSE,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (version_id, user_id)
);

COMMENT ON TABLE team_service_offering_version_members IS '服务项目版本成员快照表（记录版本创建时的团队成员构成）';

CREATE INDEX idx_tsos_service_offering_id ON team_service_offering_skills(service_offering_id);
CREATE INDEX idx_tsos_skill_id ON team_service_offering_skills(skill_id);
CREATE INDEX idx_tsos_team_id ON team_service_offering_skills(team_id);

CREATE INDEX idx_sv_skill_requirements_version_id ON service_version_skill_requirements(service_version_id);
CREATE INDEX idx_sv_skill_requirements_skill_team ON service_version_skill_requirements(skill_id, team_id);

CREATE INDEX idx_tsoe_service_offering_id ON team_service_offering_events(service_offering_id);
CREATE INDEX idx_tsoe_operator_user_id ON team_service_offering_events(operator_user_id);
CREATE INDEX idx_tsoe_created_at ON team_service_offering_events(created_at DESC);

-- 茶订单服务项目关联索引
CREATE INDEX idx_tea_orders_service_offering_id ON tea_orders(service_offering_id);
CREATE INDEX idx_tea_orders_service_version_id ON tea_orders(service_version_id);

CREATE INDEX idx_tea_order_members_order_id ON tea_order_members(tea_order_id);
CREATE INDEX idx_tea_order_members_user_id ON tea_order_members(user_id);
CREATE INDEX idx_tea_order_members_team_member_id ON tea_order_members(team_member_id);
CREATE INDEX idx_handicraft_participants_handicraft_id ON handicraft_participants(handicraft_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_handicraft_participants_user_id ON handicraft_participants(user_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_handicraft_ratings_handicraft_id ON handicraft_ratings(handicraft_id);
CREATE INDEX idx_member_order_scores_order_id ON member_order_scores(tea_order_id);
CREATE INDEX idx_member_order_scores_user_id ON member_order_scores(user_id);

-- ============================================
-- 表注释
-- ============================================

COMMENT ON TABLE skills IS '技能表';
COMMENT ON TABLE skill_users IS '用户技能记录表';
COMMENT ON TABLE skill_teams IS '团队技能记录表';
COMMENT ON TABLE magics IS '法力表';
COMMENT ON TABLE magic_users IS '用户法力记录表';
COMMENT ON TABLE magic_teams IS '团队法力记录表';
COMMENT ON TABLE handicrafts IS '手艺表';
COMMENT ON TABLE handicraft_contributors IS '手艺协助者表';
COMMENT ON TABLE inaugurations IS '开工仪式表';
COMMENT ON TABLE process_records IS '过程记录表';
COMMENT ON TABLE endings IS '结束仪式表';
COMMENT ON TABLE evidences IS '凭据表';
COMMENT ON TABLE handicraft_evidences IS '手工艺凭据关联表';
COMMENT ON TABLE see_seek_look_evidences IS '"看看"凭据关联表';
COMMENT ON TABLE goods_projects IS '项目物资表';
COMMENT ON TABLE goods_project_readiness IS '项目物资准备状态表';
COMMENT ON TABLE hazards IS '隐患表';
COMMENT ON TABLE risks IS '风险表';
COMMENT ON TABLE safety_measures IS '安全措施表';
COMMENT ON TABLE safety_protections IS '安全防护表';
COMMENT ON TABLE see_seeks IS '看看检查表';
COMMENT ON TABLE brain_fires IS '脑火(头脑风暴)表';
COMMENT ON TABLE suggestions IS '建议表';
COMMENT ON TABLE team_service_offerings IS '团队服务项目表（团队可承诺能力）';
COMMENT ON TABLE team_service_offering_versions IS '团队服务项目版本表（上架锁定的不可变快照）';
COMMENT ON TABLE team_service_offering_skills IS '团队服务项目技能关联表（能力依据）';
COMMENT ON TABLE service_version_skill_requirements IS '服务版本技能要求表（服务版本能力与岗位快照）';
COMMENT ON TABLE team_service_offering_events IS '团队服务项目生命周期事件表';
COMMENT ON COLUMN team_service_offerings.status IS '0-未知，1-草稿，2-待审核，3-已上架，4-暂停接单，5-已婉拒，6-已下架，7-已废止';
COMMENT ON COLUMN team_service_offerings.availability IS '0-未知，1-当前可接，2-暂时不可接；"产能已满"由进行中的茶订单数量派生，不落库';
COMMENT ON COLUMN team_service_offerings.estimated_minutes IS '预计耗时，单位分钟';
COMMENT ON COLUMN team_service_offerings.price_milligrams IS '服务价格，单位毫克（星茶），1克=1000毫克';
COMMENT ON COLUMN team_service_offerings.current_version_id IS '当前在架版本ID，未上架为NULL';
COMMENT ON COLUMN team_service_offerings.approved_by IS '审核人用户ID，须为见证者团队成员，未审核为NULL';
COMMENT ON COLUMN team_service_offering_versions.version_major IS '版本号第1位：CEO变动时递增';
COMMENT ON COLUMN team_service_offering_versions.version_minor IS '版本号第2位：核心成员(CTO/CMO/CFO)变动时递增';
COMMENT ON COLUMN team_service_offering_versions.version_patch IS '版本号第3位：普通成员(品茶师)变动时递增';
COMMENT ON COLUMN team_service_offering_versions.is_current IS '是否为当前在架版本，每个服务项目最多一个';
COMMENT ON COLUMN team_service_offering_skills.required_level IS '要求的团队技能等级，1-9，对应 skill_teams.level';
COMMENT ON COLUMN team_service_offering_events.action IS '提交审核/审核通过/审核婉拒/暂停接单/恢复接单/下架/废止';
COMMENT ON COLUMN team_service_offering_events.reason IS '操作原因，默认"-"';
COMMENT ON COLUMN tea_orders.service_offering_id IS '茶订单对应的团队服务项目';
COMMENT ON COLUMN tea_orders.service_version_id IS '下单时锁定的服务项目版本，历史订单始终显示该版本';
COMMENT ON COLUMN tea_orders.agreed_price_milligrams IS '下单时锁定的成交价格快照（毫克）';
COMMENT ON TABLE tea_order_members IS '茶订单上场成员快照表';
COMMENT ON COLUMN tea_order_members.skill_level_snapshot IS '订单创建时成员技能等级快照';
COMMENT ON COLUMN tea_order_members.team_role_snapshot IS '订单创建时团队职务快照';

-- 消息系统表注释
COMMENT ON TABLE message_boxes IS '消息盒子表';
COMMENT ON TABLE messages IS '消息表';
COMMENT ON COLUMN message_boxes.type IS '消息盒子类型：1-家庭，2-团队';
COMMENT ON COLUMN message_boxes.object_id IS '绑定对象ID：家庭ID或团队ID';
COMMENT ON COLUMN message_boxes.count IS '存量消息数量';
COMMENT ON COLUMN message_boxes.max_count IS '存活最大消息数量，默认199';
COMMENT ON COLUMN messages.sender_type IS '发送者类型：1-家庭，2-团队';
COMMENT ON COLUMN messages.receiver_type IS '接收者类型：0-全体，1-成员';
COMMENT ON COLUMN messages.receiver_id IS '接收者ID，全体时为0';

-- 字段注释
COMMENT ON COLUMN teams.class IS '团队类型：0-系统团队，1-开放式，2-封闭式，3-线下茶会家庭临时监护团队，10-开放式草团，20-封闭式草团，31-已婉拒开放式，32-已婉拒封闭式草团';
COMMENT ON COLUMN teams.nature IS '团队性质：0-未知/特殊，1-职业团队，2-业余团队';
COMMENT ON COLUMN teams.tags IS '分类标签，逗号分隔，如"诗词书法,文化艺术"；职业团队必须从 industry_tags 白名单中选取';
COMMENT ON COLUMN groups.class IS '集团类型：1-开放式，2-封闭式，10-开放式草集团，20-封闭式草集团，31-已婉拒开放式草集团，32-已婉拒封闭式草集团';
COMMENT ON COLUMN groups.nature IS '集团性质：0-未知/特殊，1-职业集团，2-业余集团';
COMMENT ON COLUMN groups.tags IS '分类标签，逗号分隔，如"诗词书法,文化艺术"';

-- ============================================
-- 索引优化
-- ============================================

-- 团队表索引
CREATE INDEX idx_teams_deleted_at ON teams(deleted_at);
CREATE INDEX idx_teams_class ON teams(class);
CREATE INDEX idx_teams_founder_id ON teams(founder_id);
CREATE INDEX idx_teams_abbreviation ON teams(abbreviation);

-- 团队成员表索引
CREATE INDEX idx_team_members_team_id ON team_members(team_id);
CREATE INDEX idx_team_members_user_id ON team_members(user_id);
CREATE INDEX idx_team_members_status ON team_members(status);
CREATE INDEX idx_team_members_role ON team_members(role);

-- 集团表索引
CREATE INDEX idx_groups_deleted_at ON groups(deleted_at);
CREATE INDEX idx_groups_class ON groups(class);
CREATE INDEX idx_groups_nature ON groups(nature);
CREATE INDEX idx_groups_founder_id ON groups(founder_id);
CREATE INDEX idx_groups_first_team_id ON groups(first_team_id);

-- 集团成员表索引
CREATE INDEX idx_group_members_group_id ON group_members(group_id);
CREATE INDEX idx_group_members_team_id ON group_members(team_id);
CREATE INDEX idx_group_members_status ON group_members(status);
CREATE INDEX idx_group_members_deleted_at ON group_members(deleted_at);
CREATE INDEX idx_group_members_level ON group_members(level);

-- 用户表索引
CREATE INDEX idx_users_email ON users(email);

-- 家庭表索引
CREATE INDEX idx_families_deleted_at ON families(deleted_at);
CREATE INDEX idx_families_author_id ON families(author_id);
CREATE INDEX idx_families_author_deleted ON families(author_id, deleted_at);
CREATE INDEX idx_families_perspective_user ON families(perspective_user_id);

-- 家庭消息偏好索引
CREATE INDEX idx_family_message_prefs_user ON family_message_preferences(user_id);
CREATE INDEX idx_family_message_prefs_family ON family_message_preferences(family_id);
CREATE INDEX idx_family_message_prefs_user_family ON family_message_preferences(user_id, family_id);

-- 家庭关联表索引
CREATE INDEX idx_family_relations_family1 ON family_relations(family_id_1);
CREATE INDEX idx_family_relations_family2 ON family_relations(family_id_2);
CREATE INDEX idx_family_relations_status ON family_relations(status);
CREATE INDEX idx_family_relations_type ON family_relations(relation_type);
CREATE INDEX idx_family_relations_deleted ON family_relations(deleted_at);
CREATE INDEX idx_family_relations_families ON family_relations(family_id_1, family_id_2, status);

-- 会话表索引
CREATE INDEX idx_sessions_user_id ON sessions(user_id);
CREATE INDEX idx_sessions_uuid ON sessions(uuid);

-- 复合索引优化常见查询
CREATE INDEX idx_team_members_team_user ON team_members(team_id, user_id);
CREATE INDEX idx_group_members_group_team ON group_members(group_id, team_id);
CREATE INDEX idx_teams_class_deleted ON teams(class, deleted_at);
CREATE INDEX idx_groups_class_deleted ON groups(class, deleted_at);

-- tags字段全文搜索索引（使用GIN索引提高搜索性能）
CREATE INDEX IF NOT EXISTS idx_teams_tags ON teams USING gin(to_tsvector('simple', tags));
CREATE INDEX IF NOT EXISTS idx_groups_tags ON groups USING gin(to_tsvector('simple', tags));

-- ============================================
-- 见证者身份与作业记录
-- ============================================

-- 永久见证者身份：member_no 不可复用；状态退役只停止新作业，不删除历史记录。
-- user_id 关联实际登录账号；人类见证者与 AGI 账号都使用同一身份登记机制。
CREATE TABLE verifier_identities (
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

CREATE INDEX idx_verifier_identities_user ON verifier_identities(user_id);
CREATE INDEX idx_verifier_identities_status ON verifier_identities(status);

COMMENT ON TABLE verifier_identities IS '永久见证者身份登记；member_no一经分配不得复用，退役只更新状态';
COMMENT ON COLUMN verifier_identities.status IS '1启用，2暂停，3退役';
COMMENT ON COLUMN verifier_identities.work_scopes IS '逗号分隔作业范围，如skill-review,tea-circle-analysis';

-- 通用作业记录：保存执行事实，不保存敏感正文原文。
CREATE TABLE verifier_work_records (
    id                    BIGSERIAL PRIMARY KEY,
    uuid                  VARCHAR(64) NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    verifier_identity_id  INTEGER NOT NULL REFERENCES verifier_identities(id),
    executing_user_id     INTEGER REFERENCES users(id),
    task_type             VARCHAR(64) NOT NULL CHECK (task_type IN ('skill-review','tea-circle-analysis','tea-speech-analysis','source-research','human-review','host-discipline')),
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

CREATE INDEX idx_verifier_work_identity ON verifier_work_records(verifier_identity_id, created_at DESC);
CREATE INDEX idx_verifier_work_subject ON verifier_work_records(subject_type, subject_uuid, created_at DESC);
CREATE INDEX idx_verifier_work_task ON verifier_work_records(task_type, created_at DESC);

COMMENT ON TABLE verifier_work_records IS '见证者各作业模块的可追溯执行记录；敏感正文仅保留哈希或摘要';
COMMENT ON COLUMN verifier_work_records.outcome IS '例如submitted,approved,rejected,deferred,failed';

-- 数据库任务租约：避免同一作业被多个见证者重复执行。
CREATE TABLE verifier_task_leases (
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

CREATE UNIQUE INDEX idx_verifier_task_active_unique
    ON verifier_task_leases(task_type, subject_type, subject_uuid)
    WHERE status = 'active';
CREATE INDEX idx_verifier_task_expiry ON verifier_task_leases(status, lease_expires_at);

-- 独立意见：不同见证者并列保存，不静默合并或覆盖。
CREATE TABLE verifier_independent_opinions (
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

CREATE INDEX idx_verifier_opinions_subject ON verifier_independent_opinions(subject_type, subject_uuid, created_at DESC);
CREATE INDEX idx_verifier_opinions_identity ON verifier_independent_opinions(verifier_identity_id, created_at DESC);

COMMENT ON TABLE verifier_task_leases IS '见证者作业认领租约；租约期满可由热备用见证者接手';
COMMENT ON TABLE verifier_independent_opinions IS '不同见证者的独立意见并列记录，不自动合并或形成单一裁决';

-- ============================================
-- 主持人处罚与打码（HOST_PUNISHMENT_MASKING_SPEC）
-- 对应迁移：sql/migration_host_discipline.sql
-- ============================================

-- 用户积分周期字段
ALTER TABLE users ADD COLUMN IF NOT EXISTS discipline_points INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN IF NOT EXISTS discipline_period_start TIMESTAMPTZ;
ALTER TABLE users ADD COLUMN IF NOT EXISTS discipline_blacklisted BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE users ADD COLUMN IF NOT EXISTS discipline_blacklisted_at TIMESTAMPTZ;
ALTER TABLE users ADD COLUMN IF NOT EXISTS discipline_blacklisted_reason TEXT;

COMMENT ON COLUMN users.discipline_points IS '当前 365 天周期内累计违规扣分（0-12）';
COMMENT ON COLUMN users.discipline_period_start IS '当前积分周期开始时间（注册日 00:00 对齐）';
COMMENT ON COLUMN users.discipline_blacklisted IS '永久黑名单；不随积分周期清除';

-- 冻结状态（可撤销）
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

-- 处罚记录（红牌须 human_confirmed=true 生效）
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

-- 打码记录（结果写入时固定一次）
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

-- 申诉记录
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
