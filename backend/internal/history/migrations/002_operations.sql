CREATE TABLE cloudpulse_alert_rules (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL,
    metric text NOT NULL CHECK (metric IN ('error_rate','latency','throughput','postgres','redis','kafka','collector')),
    source text NOT NULL CHECK (source IN ('local','generated','system')),
    severity text NOT NULL CHECK (severity IN ('warning','critical')),
    operator text NOT NULL CHECK (operator IN ('above','below')),
    threshold double precision NOT NULL,
    interval_seconds integer NOT NULL CHECK (interval_seconds BETWEEN 5 AND 300),
    sustain_seconds integer NOT NULL CHECK (sustain_seconds BETWEEN 0 AND 3600),
    cooldown_seconds integer NOT NULL CHECK (cooldown_seconds BETWEEN 0 AND 86400),
    enabled boolean NOT NULL DEFAULT true,
    last_evaluation timestamptz,
    pending_since timestamptz,
    cooldown_until timestamptz
);

CREATE TABLE cloudpulse_alerts (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    rule_id bigint NOT NULL REFERENCES cloudpulse_alert_rules(id),
    rule_name text NOT NULL,
    metric text NOT NULL,
    source text NOT NULL,
    severity text NOT NULL,
    observed double precision NOT NULL,
    opened_at timestamptz NOT NULL,
    acknowledged_at timestamptz,
    resolved_at timestamptz,
    resolution text
);

CREATE UNIQUE INDEX cloudpulse_alerts_one_open ON cloudpulse_alerts(rule_id) WHERE resolved_at IS NULL;
CREATE INDEX cloudpulse_alerts_resolved_at ON cloudpulse_alerts(resolved_at) WHERE resolved_at IS NOT NULL;

CREATE TABLE cloudpulse_operational_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    occurred_at timestamptz NOT NULL,
    severity text NOT NULL CHECK (severity IN ('info','warning','critical')),
    source text NOT NULL,
    event_type text NOT NULL,
    message text NOT NULL,
    detail jsonb NOT NULL DEFAULT '{}'::jsonb
);

CREATE INDEX cloudpulse_events_time ON cloudpulse_operational_events(occurred_at, id);
CREATE INDEX cloudpulse_events_source ON cloudpulse_operational_events(source, id DESC);
