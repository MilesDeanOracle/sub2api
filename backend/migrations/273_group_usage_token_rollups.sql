-- /admin/groups 与公开快照的分组 token（输入 / 缓存写入 / 缓存读取）预聚合。
--
-- 此前 token 指标每次都对 usage_logs 全表做聚合，现在沿用分组日汇总的水位机制：
--   * usage_group_daily_rollups 增加三列 token，供“累计”使用；
--   * 新增 usage_group_hourly_token_rollups（只保留最近 8 天），供“24 小时 / 7 天”滚动窗口使用。
-- 两者都由后台汇总作业（SyncGroupUsageRollups）从 usage_logs 计算，是派生数据：
-- 删空或出错后会按水位自动重建，不参与扣费、余额、计费去重等任何资金流程。
--
-- 本迁移不修改任何触发器，也不访问 usage_logs。
-- 前提：usage_logs 的 token 列只在插入时写入，之后不再修改（写入 SQL 均为 ON CONFLICT DO NOTHING）。
-- 现有失效触发器只监听 created_at / group_id / actual_cost 的变化，以及插入与删除；
-- 如果以后手工用 SQL 修改了历史 token，需要把 usage_group_rollup_state.closed_before 重置到受影响日期触发重算。

SET LOCAL lock_timeout = '5s';

-- PostgreSQL 11 起带常量默认值的加列只改表定义，不重写表。
ALTER TABLE usage_group_daily_rollups
    ADD COLUMN IF NOT EXISTS input_tokens BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS cache_creation_tokens BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS cache_read_tokens BIGINT NOT NULL DEFAULT 0;

COMMENT ON COLUMN usage_group_daily_rollups.input_tokens IS '该日该分组 usage_logs.input_tokens 之和；依赖“usage_logs token 列只插入不修改”的前提。';
COMMENT ON COLUMN usage_group_daily_rollups.cache_creation_tokens IS '该日该分组 usage_logs.cache_creation_tokens 之和；依赖“usage_logs token 列只插入不修改”的前提。';
COMMENT ON COLUMN usage_group_daily_rollups.cache_read_tokens IS '该日该分组 usage_logs.cache_read_tokens 之和；依赖“usage_logs token 列只插入不修改”的前提。';

CREATE TABLE IF NOT EXISTS usage_group_hourly_token_rollups (
    bucket_start TIMESTAMPTZ NOT NULL,
    group_id BIGINT NOT NULL,
    input_tokens BIGINT NOT NULL DEFAULT 0,
    cache_creation_tokens BIGINT NOT NULL DEFAULT 0,
    cache_read_tokens BIGINT NOT NULL DEFAULT 0,
    computed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (bucket_start, group_id)
);

COMMENT ON TABLE usage_group_hourly_token_rollups IS '按服务端时区整点聚合的分组 token，只保留最近 8 天，由分组用量汇总作业维护；依赖“usage_logs token 列只插入不修改”的前提。';
COMMENT ON COLUMN usage_group_hourly_token_rollups.bucket_start IS '服务端时区整点的起始时刻。';
COMMENT ON COLUMN usage_group_hourly_token_rollups.input_tokens IS '该小时该分组 usage_logs.input_tokens 之和。';
COMMENT ON COLUMN usage_group_hourly_token_rollups.cache_creation_tokens IS '该小时该分组 usage_logs.cache_creation_tokens 之和。';
COMMENT ON COLUMN usage_group_hourly_token_rollups.cache_read_tokens IS '该小时该分组 usage_logs.cache_read_tokens 之和。';

-- 已有日桶没有 token 数据：把发布水位重置到最早值，让后台汇总作业全量回填保留期内的日桶与小时桶。
-- 回填完成前，查询会因水位失效而退回直接查 usage_logs，结果仍然正确，只是慢一些。
UPDATE usage_group_rollup_state
SET closed_before = DATE '1970-01-01',
    building_until = NULL,
    build_dirty_from = NULL,
    updated_at = NOW()
WHERE id = 1;
