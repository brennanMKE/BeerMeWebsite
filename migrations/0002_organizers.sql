-- Organizers: who may use /admin (PRD §5.3, milestone 3). Identity comes from
-- the Portiko provider at accounts.beerbeerbeer.me; authorization is ours.
-- A row with no subject yet is an invitation for that email: the first
-- sign-in with that verified email links it.

CREATE TABLE organizers (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    subject         text UNIQUE,                 -- Portiko subject, set on first sign-in
    email           text NOT NULL,
    display_name    text NOT NULL DEFAULT '',
    is_admin        boolean NOT NULL DEFAULT false,
    invited_by      uuid REFERENCES organizers(id),
    created_at      timestamptz NOT NULL DEFAULT now(),
    last_sign_in_at timestamptz,
    disabled_at     timestamptz
);
CREATE UNIQUE INDEX organizers_email ON organizers (lower(email));

-- What changed, by whom.
CREATE TABLE audit_log (
    id       bigserial PRIMARY KEY,
    actor    uuid REFERENCES organizers(id),
    action   text NOT NULL,          -- e.g. organizer.sign_in, organizer.created
    subject  text NOT NULL DEFAULT '',
    detail   jsonb NOT NULL DEFAULT '{}',
    at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_log_at ON audit_log (at DESC);
