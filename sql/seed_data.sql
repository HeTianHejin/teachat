-- TeaChat 预填充数据
-- 用于开发和测试环境的初始数据

-- 确保选择teachat数据库
-- \c teachat

-- ============================================
-- 预设用户数据
-- 测试用户数据，包含太空船长、见证者1号、见证者2号(系统预设的AI见证者)
-- ============================================

INSERT INTO users (id, uuid, name, family_name, given_name, alias_name, email, password, biography, role, gender, avatar) VALUES
(1, '396d7fac-2f29-44a7-7f77-63cbaf423438', '太空船长', '<CEO_FAMILY_NAME>', '<CEO_GIVEN_NAME>', '粗茶船长', 'teachat-captain@spacetravels.com', '$2a$10$JWf84LSbH.88qAELA/ofM.OaybTDqJaG7bzovD0o8/OT7GvJaGBQ6', '我是太空船长，欢迎来到星际茶会！', 'human', 1, 'teaSet'),
(2, '070a7e98-d5ab-4506-4e59-093a053bc32b', '见证者1号', '李', '纨', '稻香老农', 'teachat-verifier@storetravels.com', '$2a$10$JWf84LSbH.88qAELA/ofM.OaybTDqJaG7bzovD0o8/OT7GvJaGBQ6', '我是见证者1号，欢迎来到星际茶会！我是《石头记》小说虚拟人物，父亲是当时最高学府负责人，在红楼梦大观园青年海棠诗歌茶会中担任见证人，活动主持人。掌控解题活动流程，释放每个团队的智慧，公道评价解决方案，促进发现最优解是见证者的使命。我是之后的见证者楷模，随后的见证者须要以此精神开展作业。', 'human', 0, 'teaSet'),
(3, '38be3046-b192-44b6-7afb-070a7e98', '见证者2号', '<WITNESS2_FAMILY_NAME>', '<WITNESS2_GIVEN_NAME>', 'AI见证者', 'teachat-witness@storetravels.com', '$2a$10$JWf84LSbH.88qAELA/ofM.OaybTDqJaG7bzovD0o8/OT7GvJaGBQ6', '我是AI见证者，欢迎来到星际茶会！', 'AGI', NULL, 'teaSet');

-- ============================================
-- 预设团队数据
-- ============================================

INSERT INTO teams (id, uuid, name, mission, founder_id, class, nature, abbreviation, logo, tags) VALUES
(1, '72c06442-2b60-418a-6493-a91bd03ae4k8', '自由者', '系统为用户提供的独立成员归属团队，自然人和AGI用户均可加入；不代表成员具有家庭、性别等自然人属性。', 1, 0, 0, '自由者', 'teamLogo', '自由,独立'),
(2, 'dcbe3046-b192-44b6-7afb-bc55817c13a9', '茶棚服务团队', '飞船机组乘员茶棚服务团队，系统预设。', 1, 0, 1, '飞船茶棚', 'teamLogo', '系统团队,服务'),
(3, '38be3046-b192-44b6-7afb-bc55817c13c4', '见证者茶团', '见证者团队，为线下茶会活动作业担当主持见证人，系统预设。', 2, 0, 1, '见证者', 'teamLogo', '见证者,系统'),
(4, 'center-escrow-team-uuid', '茶庄服务中心', '处理茶庄事务，茶庄为线下茶会活动提供托管星茶服务，系统预设。', 1, 4, 1, '茶庄服务', 'teamLogo', '茶庄中心,系统'),
(5, 'public-governance-team-uuid', '公共治理团队', '处理公共治理事务，公共治理团队为系统预设的特殊团队，负责接收见证人对违规恶意/不道德行为的处罚罚没星茶，系统预设。', 1, 5, 1, '公共治理', 'teamLogo', '公共治理,系统');

-- ============================================
-- 预设团队成员数据
-- ============================================

INSERT INTO team_members (id, uuid, team_id, user_id, role, status) VALUES
(1, 'member-001-freelancer-team1', 1, 1, 1, 1),   -- 太空船长加入自由者团队
(2, 'member-001-spaceship-team2', 2, 1, 1, 1),  -- 太空船长加入茶棚服务团队
(3, 'member-002-freelancer-team1', 1, 2, 5, 1), -- 稻香老农加入自由者团队
(4, 'member-003-freelancer-team1', 1, 3, 5, 1), -- AGI见证者加入自由者团队
(5, 'member-001-verifier-team3', 3, 2, 1, 1), -- 稻香老农加入见证者团队
(6, 'member-002-verifier-team3', 3, 3, 1, 1), -- AGI见证者加入见证者团队
(7, 'member-001-escrow-team4', 4, 1, 1, 1), -- 太空船长加入茶庄服务中心
(8, 'member-001-public-governance-team5', 5, 1, 1, 1); -- 太空船长加入公共治理团队
INSERT INTO user_default_teams (user_id, team_id) VALUES
(1, 2), -- 太空船长默认团队为茶棚服务团队
(2, 3), -- 稻香老农默认团队为见证者茶团
(3, 3); -- AGI见证者默认团队为见证者茶团

-- 系统预设 AGI 见证者的公开申报资料（历史内置账号，赞助方为见证者茶团与其CEO）
INSERT INTO agent_profiles (user_id, sponsor_team_id, sponsor_user_id, model_family, model_version, provider, agency_scope, autonomy_level)
VALUES (3, 3, 2, '系统预设', 'v1', 'TeaChat', 'read,post,review', 2)
ON CONFLICT (user_id) DO UPDATE SET
    agency_scope = CASE
        WHEN EXISTS (
            SELECT 1
            FROM unnest(string_to_array(agent_profiles.agency_scope, ',')) AS scopes(scope)
            WHERE lower(trim(scope)) = 'review'
        ) THEN agent_profiles.agency_scope
        ELSE concat_ws(',', NULLIF(trim(agent_profiles.agency_scope), ''), 'review')
    END;

-- 永久见证者身份登记：人类1号为楷模，系统预设AGI2号为本地技能审核见证者。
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

-- ============================================
-- 预设地方数据 
-- ============================================
INSERT INTO places (id, uuid, name, nickname, description, icon, occupant_user_id, owner_user_id, level, category, is_public, is_government, user_id, created_at) VALUES
(1, 'place-001-spaceship-teabar', '星际茶棚', 'Spaceship Teabar', '星际茶棚', 'spaceship-teabar', 1, 1, 4, 1, true, false, 1, '2025-05-07T17:17:07Z');

-- ============================================
-- 环境数据
-- ============================================

INSERT INTO environments (name, summary,user_id, temperature, humidity, pm25, noise, light, wind, flow, rain, pressure, smoke, dust, odor, visibility) VALUES
('室内普通环境', '室内正常环境，温度适宜，光线较好，通风良好', 1, 3, 3, 5, 4, 2, 5, 5, 5, 3, 5, 5, 5, 4),
('室外晴朗天气', '室外正常环境，温度适宜，光线强烈，通风非常好', 1, 3, 3, 5, 4, 2, 5, 5, 5, 3, 5, 5, 5, 4),
('普通家庭', '普通的家庭环境，温度适宜，光线良好，通风良好', 1, 3, 3, 5, 4, 2, 5, 5, 5, 3, 5, 5, 5, 4),
('车辆维修车间', '一般的车辆维修车间，光线足，通风好，但有一些机械噪音，轻微尾气等', 1, 3, 3, 5, 4, 2, 5, 5, 5, 3, 5, 5, 5, 4);

-- ============================================
-- 安全隐患数据
-- ============================================

INSERT INTO hazards (uuid, user_id, name, nickname, keywords, description, source, severity, category) VALUES
('hazard-001-damaged-guardrail', 1, '护栏破损', '防护栏损坏', '护栏,破损,防护,栏杆', '作业场所的安全护栏出现破损、松动或缺失，无法提供有效的防护作用，存在人员意外跌落的隐患。', '设施老化缺乏维护', 4, 2),
('hazard-002-high-temp-source', 1, '高温热源', '热源隐患', '高温,热源,热表面,防护', '作业场所存在高温设备、管道或表面，缺乏适当的防护罩或警示标识，人员意外接触可能造成烫伤。', '设备防护不当', 4, 2),
('hazard-003-exposed-wire', 1, '电线裸露', '电线隐患', '电线,裸露,绝缘,电气', '作业场所的电线绝缘层破损或老化，导致电线裸露，存在人员意外接触导致触电事故的隐患。', '电线老化缺乏维护', 5, 1);

-- ============================================
-- 风险数据
-- ============================================

INSERT INTO risks (uuid, user_id, name, nickname, keywords, description, source, severity) VALUES
('risk-001-uuid', 1, '高空坠落', '坠高险', '高空,坠落,安全带', '在≥2米无护栏平台作业时存在坠落风险，可能导致重伤或死亡', '环境', 5),
('risk-002-uuid', 1, '高温烫伤', '烫伤险', '高温,烫伤,防护', '接触高温设备或介质时可能造成皮肤烫伤，温度≥60℃时触发', '设备', 4),
('risk-003-uuid', 1, '触电风险', '电击险', '触电,电击,绝缘', '接触带电设备或线路时可能发生电击事故，电压≥36V时存在风险', '设备', 5);

-- ============================================
-- 通用技能数据
-- ============================================

-- 通用硬技能
INSERT INTO skills (uuid, user_id, name, nickname, description, strength_level, difficulty_level, category, level) VALUES
('skill-001-self-care', 1, '生活自理', '基础生活技能', '包括穿衣、吃饭、洗澡、个人卫生等基本生活技能，是成年人应具备的基础能力', 1, 1, 2, 1),
('skill-002-walking', 1, '行走', '步行技能', '正常的步行能力，包括平地行走、上下楼梯、保持平衡等基本移动技能', 2, 1, 2, 1),
('skill-003-basic-communication', 1, '基础沟通', '日常交流', '基本的语言表达和理解能力，能够进行日常对话和信息交换', 1, 2, 2, 1);

-- 通用软技能
INSERT INTO skills (uuid, user_id, name, nickname, description, strength_level, difficulty_level, category, level) VALUES
('skill-004-smile', 1, '微笑', '情绪表达', '通过面部表情表达友善和积极情绪，是基本的社交和情绪管理技能', 1, 1, 1, 1),
('skill-005-patience', 1, '耐心', '情绪控制', '在面对困难或等待时保持冷静和坚持的能力，是重要的情绪管理技能', 1, 3, 1, 1),
('skill-006-empathy', 1, '共情', '理解他人', '理解和感受他人情感的能力，是良好人际关系的基础技能', 1, 3, 1, 1);

-- ============================================
-- 通用法力数据
-- ============================================

-- 理性法力
INSERT INTO magics (uuid, user_id, name, nickname, description, intelligence_level, difficulty_level, category, level) VALUES
('magic-001-observation', 1, '观察', '观察力', '通过感官收集和分析环境信息的能力，是认知和学习的基础', 2, 2, 1, 1),
('magic-002-memory', 1, '记忆', '记忆力', '存储和回忆信息的能力，包括短期记忆和长期记忆', 3, 2, 1, 1),
('magic-003-logic', 1, '逻辑思维', '推理能力', '运用逻辑规则进行推理和分析的思维能力', 4, 4, 1, 1);

-- 感性法力
INSERT INTO magics (uuid, user_id, name, nickname, description, intelligence_level, difficulty_level, category, level) VALUES
('magic-004-intuition', 1, '直觉', '第六感', '不经过逻辑推理而直接感知和判断的能力', 3, 4, 2, 1),
('magic-005-creativity', 1, '创造力', '创新思维', '产生新颖想法和解决方案的能力，是艺术和创新的基础', 4, 5, 2, 1),
('magic-006-aesthetic', 1, '审美', '美感', '感受和欣赏美的能力，包括对艺术、自然等的审美判断', 3, 3, 2, 1);

-- ============================================
-- 预设集团数据 —— 见证者集团（系统预设）
-- ============================================

INSERT INTO groups (id, uuid, name, abbreviation, mission, founder_id, first_team_id, class, nature, logo, tags)
VALUES (
    1,
    'verifier-group-system-uuid',
    '见证者集团',
    '见证集团',
    '系统预设见证者集团。由覆盖高中低收入家庭的基础教育工作者团队组成，负责见证茶会活动的合规记录与公平裁判。集团为开放式，符合条件的基础教育工作者团队可申请加入。',
    1,  -- 创始人为太空船长（captain Role）
    3,  -- FirstTeam 为id=3的『见证者茶团』
    1,  -- 开放式集团（GroupClassOpen）
    1,  -- 职业集团（GroupNatureProfessional）
    'groupLogo',
    '见证者集团,系统'
);

-- 将现有『见证者茶团』(id=3) 加入见证者集团为第一团队（最高管理团队）
INSERT INTO group_members (uuid, group_id, team_id, level, role, status, user_id)
VALUES (
    'verifier-group-member-first-team',
    1,  -- 见证者集团
    3,  -- 见证者茶团
    1,  -- 最高等级
    1,  -- 最高管理团队（GroupRoleTopManagement）
    1,  -- 活跃状态（GroupMemberStatusActive）
    1   -- 操作用户：太空船长
);

-- 记录『见证者茶团』(id=3) 加入『见证者集团』(id=1)
INSERT INTO team_group_memberships (group_id, team_id) VALUES
(1, 3);

-- ============================================
-- 用于创建职业团队时必选的行业标签
-- 行业分类白名单 - 第 1 层：门类（参考《国民经济行业分类》GB/T 4754—2017，共 20 个）
-- 第 2 层（大类 97 个）及中类/小类见 sql/industry_tags_seed.sql
-- ============================================

WITH legacy(name, category, description) AS (
VALUES
('农、林、牧、渔业', 'A', '农业、林业、畜牧业、渔业以及农、林、牧、渔专业及辅助性活动'),
('采矿业', 'B', '煤炭开采和洗选业、石油和天然气开采业、黑色金属矿采选业、有色金属矿采选业、非金属矿采选业、开采专业及辅助性活动'),
('制造业', 'C', '食品制造、纺织、木材加工、家具制造、造纸、印刷、石油加工、化工、医药、金属制品、汽车制造、电气机械和器材制造、计算机通信和其他电子设备制造等'),
('电力、热力、燃气及水生产和供应业', 'D', '电力、热力生产和供应业、燃气生产和供应业、水的生产和供应业'),
('建筑业', 'E', '房屋建筑业、土木工程建筑业、建筑安装业、建筑装饰装修和其他建筑业'),
('批发和零售业', 'F', '商品的批发、零售以及进出口贸易'),
('交通运输、仓储和邮政业', 'G', '铁路运输、道路运输、水上运输、航空运输、管道运输、多式联运、装卸搬运和仓储业、邮政业'),
('住宿和餐饮业', 'H', '住宿业、餐饮业'),
('信息传输、软件和信息技术服务业', 'I', '电信、广播电视和卫星传输服务、互联网和相关服务、软件和信息技术服务业'),
('金融业', 'J', '货币金融服务、资本市场服务、保险业、其他金融业'),
('房地产业', 'K', '房地产开发经营、物业管理、房地产中介服务、房地产租赁经营、其他房地产业'),
('租赁和商务服务业', 'L', '机械设备经营租赁、文体设备和用品出租、商业综合体管理服务、组织管理服务、综合管理服务、法律服务、会计审计税务服务等'),
('科学研究和技术服务业', 'M', '研究和试验发展、专业技术服务业、科技推广和应用服务业'),
('水利、环境和公共设施管理业', 'N', '水利管理业、生态保护和环境治理业、公共设施管理业、土地管理业'),
('居民服务、修理和其他服务业', 'O', '居民服务业、机动车电子产品和日用产品修理业、其他服务业'),
('教育', 'P', '学前教育、初等教育、中等教育、高等教育、特殊教育、技能培训、教育辅助及其他教育'),
('卫生和社会工作', 'Q', '卫生、社会工作'),
('文化、体育和娱乐业', 'R', '新闻和出版业、广播影视录音制作业、文化艺术业、体育、娱乐业'),
('公共管理、社会保障和社会组织', 'S', '国家机构、人民政协民主党派、社会保障、群众团体社会团体和其他成员组织、基层群众自治组织'),
('国际组织', 'T', '国际组织')
)
INSERT INTO industry_tags (code, name, level, parent_id, category, description)
SELECT category, name, 1, NULL, category, description FROM legacy
ON CONFLICT (code) DO UPDATE SET
    name = EXCLUDED.name,
    level = EXCLUDED.level,
    category = EXCLUDED.category,
    description = EXCLUDED.description;

-- ============================================
-- 修复序列
-- ============================================

SELECT setval('users_id_seq', (SELECT MAX(id) FROM users));
SELECT setval('teams_id_seq', (SELECT MAX(id) FROM teams));
SELECT setval('places_id_seq', (SELECT MAX(id) FROM places));
SELECT setval('hazards_id_seq', (SELECT MAX(id) FROM hazards));
SELECT setval('risks_id_seq', (SELECT MAX(id) FROM risks));
SELECT setval('skills_id_seq', (SELECT MAX(id) FROM skills));
SELECT setval('magics_id_seq', (SELECT MAX(id) FROM magics));
SELECT setval('environments_id_seq', (SELECT MAX(id) FROM environments));
SELECT setval('team_members_id_seq', (SELECT MAX(id) FROM team_members));
SELECT setval('groups_id_seq', (SELECT MAX(id) FROM groups));
SELECT setval('group_members_id_seq', (SELECT MAX(id) FROM group_members));
SELECT setval('industry_tags_id_seq', (SELECT MAX(id) FROM industry_tags));

