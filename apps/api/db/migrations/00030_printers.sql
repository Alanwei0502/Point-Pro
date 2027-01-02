-- 出單機與列印工作。出單機定時來詢問、取走工作、印完回報（Star CloudPRNT）。

-- +goose Up

CREATE TYPE printer_problem AS ENUM ('paper_out', 'cover_open', 'error');

CREATE TABLE printers (
    id            uuid            PRIMARY KEY DEFAULT uuidv7(),
    brand_id      uuid            NOT NULL REFERENCES brands (id),
    location_id   uuid            NOT NULL,
    name          text            NOT NULL CHECK (char_length(name) BETWEEN 1 AND 50),
    -- 出單機網址裡的憑證，只存雜湊。
    token_hash    bytea           NOT NULL UNIQUE,
    -- 壞掉時由這一台代印；取單時才判斷，所以取消之後自動恢復。
    substitute_id uuid            CHECK (substitute_id <> id),
    polled_at     timestamptz,
    problem       printer_problem,
    created_at    timestamptz     NOT NULL DEFAULT now(),
    revoked_at    timestamptz,

    UNIQUE (brand_id, id),
    FOREIGN KEY (brand_id, location_id) REFERENCES locations (brand_id, id),
    FOREIGN KEY (brand_id, substitute_id) REFERENCES printers (brand_id, id)
);
CREATE INDEX printers_location ON printers (brand_id, location_id) WHERE revoked_at IS NULL;

CREATE TYPE print_job_state AS ENUM ('waiting', 'taken', 'printed', 'failed');

CREATE TABLE print_jobs (
    id          uuid            PRIMARY KEY DEFAULT uuidv7(),
    brand_id    uuid            NOT NULL REFERENCES brands (id),
    -- 原本要印的那一台，代印時不會改。
    printer_id  uuid            NOT NULL,
    -- 要印的內容，不是圖片（internal/ticket）。結束後清掉，這裡不留紀錄。
    content     jsonb,
    state       print_job_state NOT NULL DEFAULT 'waiting',
    taken_by    uuid,
    created_at  timestamptz     NOT NULL DEFAULT now(),
    finished_at timestamptz,

    FOREIGN KEY (brand_id, printer_id) REFERENCES printers (brand_id, id),
    FOREIGN KEY (brand_id, taken_by) REFERENCES printers (brand_id, id),
    CHECK ((state IN ('waiting', 'taken')) = (finished_at IS NULL)),
    CHECK ((finished_at IS NULL) = (content IS NOT NULL))
);
CREATE INDEX print_jobs_pending ON print_jobs (brand_id, printer_id, id) WHERE finished_at IS NULL;

ALTER TABLE printers ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON printers TO takotable_app USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, UPDATE (name, substitute_id, polled_at, problem, revoked_at) ON printers TO takotable_app;

ALTER TABLE print_jobs ENABLE ROW LEVEL SECURITY;
CREATE POLICY brand_isolation ON print_jobs TO takotable_app USING (brand_id = current_brand_id());
GRANT SELECT, INSERT, UPDATE (content, state, taken_by, finished_at) ON print_jobs TO takotable_app;

-- +goose Down

DROP TABLE print_jobs;
DROP TYPE print_job_state;
DROP TABLE printers;
DROP TYPE printer_problem;
