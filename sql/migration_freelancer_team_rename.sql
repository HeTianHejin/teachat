-- 将系统预设的 Freelancer 团队展示名称调整为“自由者”。
-- 用法：psql -d teachat -f sql/migration_freelancer_team_rename.sql
-- 可重复执行；保留团队 ID、UUID 和英文代码标识。

SET search_path TO chat, public;

UPDATE teams
SET name = '自由者',
    abbreviation = '自由者',
    mission = '系统为用户提供的独立成员归属团队，自然人和AGI用户均可加入；不代表成员具有家庭、性别等自然人属性。'
WHERE id = 1
  AND uuid = '72c06442-2b60-418a-6493-a91bd03ae4k8';