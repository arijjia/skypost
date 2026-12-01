CREATE TABLE posts (
    id          text PRIMARY KEY,
    name        text NOT NULL DEFAULT '',
    latitude    double precision NOT NULL,
    longitude   double precision NOT NULL,
    altitude_m  double precision NOT NULL DEFAULT 0,
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE cameras (
    post_id        text PRIMARY KEY REFERENCES posts (id) ON DELETE CASCADE,
    azimuth_deg    double precision NOT NULL,
    elevation_deg  double precision NOT NULL,
    hfov_deg       double precision NOT NULL,
    width          integer NOT NULL,
    height         integer NOT NULL
);
