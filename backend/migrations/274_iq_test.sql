-- IQ 测试：按分组定时用固定提示词生成 HTML 动画并公开展示。
-- 只新建 iq_test_* 表，不修改、不写入任何现有表。
SET LOCAL lock_timeout = '5s';

CREATE TABLE IF NOT EXISTS iq_test_config (
    id                      SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    -- 页面开放
    feature_enabled         BOOLEAN      NOT NULL DEFAULT false,
    visibility              VARCHAR(8)   NOT NULL DEFAULT 'admin' CHECK (visibility IN ('all','admin')),
    -- 调度与资源
    scheduler_enabled       BOOLEAN      NOT NULL DEFAULT false,
    max_concurrency         SMALLINT     NOT NULL DEFAULT 2  CHECK (max_concurrency BETWEEN 1 AND 4),
    run_timeout_seconds     INTEGER      NOT NULL DEFAULT 600 CHECK (run_timeout_seconds BETWEEN 60 AND 1800),
    max_output_tokens       INTEGER      NOT NULL DEFAULT 32768 CHECK (max_output_tokens BETWEEN 1024 AND 131072),
    public_history_limit    INTEGER      NOT NULL DEFAULT 24 CHECK (public_history_limit BETWEEN 1 AND 100),
    base_url_override       VARCHAR(500) NOT NULL DEFAULT '',
    -- 自动清理
    cleanup_enabled         BOOLEAN      NOT NULL DEFAULT true,
    cleanup_interval_hours  INTEGER      NOT NULL DEFAULT 24 CHECK (cleanup_interval_hours BETWEEN 1 AND 720),
    retention_days          INTEGER      NOT NULL DEFAULT 30 CHECK (retention_days BETWEEN 1 AND 3650),
    failed_retention_days   INTEGER      NOT NULL DEFAULT 7  CHECK (failed_retention_days BETWEEN 1 AND 3650),
    retention_per_target    INTEGER      NOT NULL DEFAULT 50 CHECK (retention_per_target = 0 OR retention_per_target BETWEEN 10 AND 1000),
    last_cleanup_at         TIMESTAMPTZ,
    last_cleanup_deleted    INTEGER      NOT NULL DEFAULT 0,
    last_cleanup_error      TEXT         NOT NULL DEFAULT '',
    -- 提示词
    prompt                  TEXT         NOT NULL,
    prompt_mode             VARCHAR(16)  NOT NULL DEFAULT 'fixed' CHECK (prompt_mode IN ('fixed','variants')),
    prompt_variants         JSONB        NOT NULL DEFAULT '[]'::jsonb,
    prompt_version          BIGINT       NOT NULL DEFAULT 1,
    prompt_updated_at       TIMESTAMPTZ  NOT NULL DEFAULT now(),
    prompt_updated_by       BIGINT       NOT NULL DEFAULT 0,
    -- 乐观锁：提示词与全局设置两个页签分开保存，避免互相覆盖
    version                 BIGINT       NOT NULL DEFAULT 1,
    updated_by              BIGINT       NOT NULL DEFAULT 0,
    updated_at              TIMESTAMPTZ  NOT NULL DEFAULT now()
);

INSERT INTO iq_test_config (id, prompt)
VALUES (1, '创建一个HTML，内容是绘制一个狐狸骑骆驼的动画，不要参考任何提示词、html')
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS iq_test_targets (
    id                   BIGSERIAL PRIMARY KEY,
    group_id             BIGINT       NOT NULL UNIQUE,
    display_name         VARCHAR(100) NOT NULL DEFAULT '',
    sort_order           INTEGER      NOT NULL DEFAULT 0,
    enabled              BOOLEAN      NOT NULL DEFAULT true,
    is_public            BOOLEAN      NOT NULL DEFAULT true,
    api_key_id           BIGINT       NOT NULL,
    protocol             VARCHAR(32)  NOT NULL CHECK (protocol IN ('chat_completions','responses','anthropic_messages')),
    model_pool           JSONB        NOT NULL DEFAULT '[]'::jsonb,
    rotation             VARCHAR(16)  NOT NULL DEFAULT 'round_robin' CHECK (rotation IN ('round_robin','random')),
    rotation_cursor      INTEGER      NOT NULL DEFAULT 0,
    interval_minutes     INTEGER      NOT NULL DEFAULT 60 CHECK (interval_minutes BETWEEN 10 AND 10080),
    jitter_seconds       INTEGER      NOT NULL DEFAULT 0  CHECK (jitter_seconds BETWEEN 0 AND 3600),
    active_start_hour    SMALLINT     CHECK (active_start_hour BETWEEN 0 AND 23),
    active_end_hour      SMALLINT     CHECK (active_end_hour BETWEEN 1 AND 24),
    traffic_gate_minutes INTEGER      NOT NULL DEFAULT 0 CHECK (traffic_gate_minutes BETWEEN 0 AND 1440),
    pinned_run_id        BIGINT,
    next_run_at          TIMESTAMPTZ,
    last_enqueued_at     TIMESTAMPTZ,
    last_skip_reason     VARCHAR(64)  NOT NULL DEFAULT '',
    last_skip_at         TIMESTAMPTZ,
    version              BIGINT       NOT NULL DEFAULT 1,
    created_by           BIGINT       NOT NULL DEFAULT 0,
    updated_by           BIGINT       NOT NULL DEFAULT 0,
    created_at           TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CHECK ((active_start_hour IS NULL) = (active_end_hour IS NULL))
);
CREATE INDEX IF NOT EXISTS iq_test_targets_due ON iq_test_targets (next_run_at) WHERE enabled;

CREATE TABLE IF NOT EXISTS iq_test_runs (
    id                  BIGSERIAL PRIMARY KEY,
    target_id           BIGINT       NOT NULL REFERENCES iq_test_targets(id) ON DELETE CASCADE,
    group_id            BIGINT       NOT NULL,
    api_key_id          BIGINT       NOT NULL,
    trigger_type        VARCHAR(16)  NOT NULL CHECK (trigger_type IN ('scheduled','manual')),
    trigger_key         VARCHAR(120) NOT NULL UNIQUE,
    triggered_by        BIGINT       NOT NULL DEFAULT 0,
    status              VARCHAR(16)  NOT NULL CHECK (status IN ('queued','running','succeeded','failed','cancelled')),
    protocol            VARCHAR(32)  NOT NULL,
    model               VARCHAR(200) NOT NULL,
    reasoning_effort    VARCHAR(16)  NOT NULL DEFAULT '',
    actual_prompt       TEXT         NOT NULL,
    prompt_version      BIGINT       NOT NULL,
    pool_slot           SMALLINT     UNIQUE CHECK (pool_slot BETWEEN 1 AND 4),
    worker_token        VARCHAR(64)  NOT NULL DEFAULT '',
    heartbeat_at        TIMESTAMPTZ,
    deadline_at         TIMESTAMPTZ,
    queued_at           TIMESTAMPTZ  NOT NULL DEFAULT now(),
    started_at          TIMESTAMPTZ,
    finished_at         TIMESTAMPTZ,
    first_text_ms       BIGINT,
    first_reasoning_ms  BIGINT,
    ttft_ms             BIGINT,
    duration_ms         BIGINT,
    input_tokens        BIGINT,
    output_tokens       BIGINT,
    reasoning_tokens    BIGINT,
    tps                 DOUBLE PRECISION,
    html_bytes          INTEGER,
    error_code          VARCHAR(64)  NOT NULL DEFAULT '',
    error_message       TEXT         NOT NULL DEFAULT '',
    hidden              BOOLEAN      NOT NULL DEFAULT false,
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CHECK ((status = 'running') = (pool_slot IS NOT NULL))
);
CREATE INDEX IF NOT EXISTS iq_test_runs_target ON iq_test_runs (target_id, id DESC);
CREATE INDEX IF NOT EXISTS iq_test_runs_queued ON iq_test_runs (queued_at, id) WHERE status = 'queued';
CREATE INDEX IF NOT EXISTS iq_test_runs_public ON iq_test_runs (target_id, finished_at DESC)
    WHERE status = 'succeeded' AND NOT hidden;
CREATE INDEX IF NOT EXISTS iq_test_runs_cleanup ON iq_test_runs (status, created_at)
    WHERE status IN ('succeeded','failed','cancelled');

CREATE TABLE IF NOT EXISTS iq_test_artifacts (
    run_id     BIGINT PRIMARY KEY REFERENCES iq_test_runs(id) ON DELETE CASCADE,
    html       TEXT        NOT NULL,
    sha256     VARCHAR(64) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
