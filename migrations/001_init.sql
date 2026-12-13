CREATE TABLE IF NOT EXISTS spaces (
    id   TEXT PRIMARY KEY,
    name TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS assets (
    id               TEXT PRIMARY KEY,
    space_id         TEXT NOT NULL REFERENCES spaces(id),
    name             TEXT NOT NULL,
    platform         TEXT NOT NULL,
    platform_version TEXT NOT NULL,
    last_scanned_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS assets_space_idx ON assets (space_id);

CREATE TABLE IF NOT EXISTS packages (
    id      BIGSERIAL PRIMARY KEY,
    name    TEXT NOT NULL,
    version TEXT NOT NULL,
    arch    TEXT NOT NULL,
    UNIQUE (name, version, arch)
);

CREATE TABLE IF NOT EXISTS asset_packages (
    asset_id   TEXT NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
    package_id BIGINT NOT NULL REFERENCES packages(id),
    PRIMARY KEY (asset_id, package_id)
);

CREATE TABLE IF NOT EXISTS cves (
    id       TEXT PRIMARY KEY,
    summary  TEXT NOT NULL,
    severity TEXT NOT NULL,
    cvss     NUMERIC(3,1) NOT NULL
);

CREATE TABLE IF NOT EXISTS cve_affects (
    cve_id        TEXT NOT NULL REFERENCES cves(id),
    package_name  TEXT NOT NULL,
    fixed_version TEXT NOT NULL,
    PRIMARY KEY (cve_id, package_name)
);
