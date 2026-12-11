CREATE TABLE cloudpulse_services (
    id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL UNIQUE
);

INSERT INTO cloudpulse_services (name) VALUES ('cloudpulse-api');

CREATE TABLE cloudpulse_records (
    digest bytea PRIMARY KEY CHECK (octet_length(digest) = 32),
    sampled_at timestamptz NOT NULL
);

CREATE INDEX cloudpulse_records_retention ON cloudpulse_records (sampled_at, digest);

CREATE TABLE cloudpulse_measurements (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    service_id integer NOT NULL REFERENCES cloudpulse_services (id),
    sampled_at timestamptz NOT NULL,
    source text NOT NULL CHECK (source IN ('local', 'generated', 'runtime')),
    metric text NOT NULL CHECK (metric IN (
        'cloudpulse.http.requests', 'cloudpulse.http.errors', 'cloudpulse.http.duration',
        'cloudpulse.runtime.heap', 'cloudpulse.runtime.goroutines'
    )),
    quantity bigint NOT NULL CHECK (quantity >= 0),
    value_sum double precision NOT NULL CHECK (value_sum >= 0)
);

CREATE INDEX cloudpulse_measurements_service_time ON cloudpulse_measurements (service_id, sampled_at);
CREATE INDEX cloudpulse_measurements_retention ON cloudpulse_measurements (sampled_at, id);
