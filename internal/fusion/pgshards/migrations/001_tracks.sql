-- Одна и та же схема на каждом шарде. Наблюдения лежат на шарде
-- hash(post_id), цели и их точки — на шарде hash(track_id).
CREATE TABLE observations (
    id              bigserial PRIMARY KEY,
    post_id         text NOT NULL,
    seq             bigint NOT NULL,
    observed_at     timestamptz NOT NULL,
    azimuth_deg     double precision NOT NULL,
    elevation_deg   double precision NOT NULL,
    target_class    smallint NOT NULL,
    local_track_id  bigint NOT NULL
);
CREATE INDEX observations_post_time ON observations (post_id, observed_at);

CREATE TABLE tracks (
    id            text PRIMARY KEY,
    state         smallint NOT NULL,
    target_class  smallint NOT NULL,
    first_seen    timestamptz NOT NULL,
    last_seen     timestamptz NOT NULL,
    latitude      double precision NOT NULL,
    longitude     double precision NOT NULL,
    altitude_m    double precision NOT NULL,
    residual_m    double precision NOT NULL,
    speed_mps     double precision NOT NULL,
    post_ids      text[] NOT NULL
);
CREATE INDEX tracks_state ON tracks (state, last_seen);

CREATE TABLE track_points (
    id          bigserial PRIMARY KEY,
    track_id    text NOT NULL REFERENCES tracks (id) ON DELETE CASCADE,
    at          timestamptz NOT NULL,
    latitude    double precision NOT NULL,
    longitude   double precision NOT NULL,
    altitude_m  double precision NOT NULL,
    residual_m  double precision NOT NULL
);
CREATE INDEX track_points_track_time ON track_points (track_id, at);
