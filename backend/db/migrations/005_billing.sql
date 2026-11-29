CREATE TABLE billing_orders (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    request_id uuid NOT NULL UNIQUE,
    buyer_hash bytea NOT NULL,
    email text NOT NULL,
    company text NOT NULL,
    plan text NOT NULL CHECK(plan IN ('starter','professional','business','enterprise')),
    monthly_cents bigint NOT NULL CHECK(monthly_cents>0),
    setup_cents bigint NOT NULL CHECK(setup_cents>=0),
    seats integer NOT NULL CHECK(seats>0),
    status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','failed','active','past_due','cancelled')),
    session_id text UNIQUE,
    customer_id text UNIQUE,
    subscription_id text UNIQUE,
    tenant_id uuid UNIQUE REFERENCES tenants(id)
);

CREATE TABLE company_subscriptions (
    tenant_id uuid PRIMARY KEY REFERENCES tenants(id),
    order_id uuid NOT NULL UNIQUE REFERENCES billing_orders(id),
    plan text NOT NULL,
    monthly_cents bigint NOT NULL,
    seat_limit integer NOT NULL CHECK(seat_limit>0),
    status text NOT NULL CHECK(status IN ('active','past_due','cancelled'))
);
CREATE TABLE edit_seats (
    tenant_id uuid NOT NULL REFERENCES company_subscriptions(tenant_id),
    person_id uuid NOT NULL REFERENCES identities(id),
    PRIMARY KEY(tenant_id,person_id)
);

CREATE TABLE billing_invoices (
    id text PRIMARY KEY,
    order_id uuid NOT NULL REFERENCES billing_orders(id),
    currency text NOT NULL CHECK(currency='chf'),
    monthly_cents bigint NOT NULL,
    setup_cents bigint NOT NULL,
    is_initial boolean NOT NULL,
    paid_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX one_initial_invoice ON billing_invoices(order_id) WHERE is_initial;
CREATE TABLE billing_events (
    id text PRIMARY KEY,
    order_id uuid NOT NULL REFERENCES billing_orders(id),
    received_at timestamptz NOT NULL DEFAULT now()
);

-- Local provider state is separate from the application's fulfilled orders.
-- Only the loopback test adapter writes these records.
CREATE TABLE fixture_subscriptions (
    order_id uuid PRIMARY KEY REFERENCES billing_orders(id),
    session_id text NOT NULL UNIQUE,
    customer_id text NOT NULL UNIQUE,
    subscription_id text NOT NULL UNIQUE,
    plan text NOT NULL,
    monthly_cents bigint NOT NULL,
    setup_cents bigint NOT NULL,
    seats integer NOT NULL,
    status text NOT NULL DEFAULT 'pending'
);
CREATE TABLE fixture_commands (
    order_id uuid NOT NULL REFERENCES fixture_subscriptions(order_id),
    operation text NOT NULL,
    command jsonb NOT NULL,
    notice jsonb NOT NULL,
    PRIMARY KEY(order_id,operation)
);
CREATE TABLE fixture_invoices (
    id text PRIMARY KEY,
    order_id uuid NOT NULL REFERENCES fixture_subscriptions(order_id),
    monthly_cents bigint NOT NULL,
    setup_cents bigint NOT NULL,
    is_initial boolean NOT NULL
);
CREATE UNIQUE INDEX one_initial_fixture_invoice ON fixture_invoices(order_id) WHERE is_initial;

-- Grant and release paid seats in the same transactions as the project roles.
CREATE FUNCTION grant_edit_seat() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE cap integer; state text;
BEGIN
    IF NEW.role NOT IN ('owner','editor') THEN RETURN NEW; END IF;
    SELECT seat_limit,status INTO cap,state FROM company_subscriptions WHERE tenant_id=NEW.tenant_id FOR UPDATE;
    IF NOT FOUND THEN RETURN NEW; END IF;
    IF EXISTS(SELECT 1 FROM edit_seats WHERE tenant_id=NEW.tenant_id AND person_id=NEW.person_id) THEN RETURN NEW; END IF;
    IF (state <> 'active' AND NEW.role <> 'owner') OR (SELECT count(*) FROM edit_seats WHERE tenant_id=NEW.tenant_id)>=cap THEN
       RAISE EXCEPTION USING ERRCODE='P0001', MESSAGE='seat_limit';
    END IF;
    INSERT INTO edit_seats VALUES(NEW.tenant_id,NEW.person_id);
    RETURN NEW;
END;
$$;
CREATE TRIGGER grant_member_seat AFTER INSERT OR UPDATE OF role ON project_members FOR EACH ROW EXECUTE FUNCTION grant_edit_seat();

CREATE FUNCTION release_edit_seat() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM 1 FROM company_subscriptions WHERE tenant_id=OLD.tenant_id FOR UPDATE;
    IF FOUND AND NOT EXISTS(SELECT 1 FROM project_members WHERE tenant_id=OLD.tenant_id AND person_id=OLD.person_id AND role IN ('owner','editor')) THEN
        DELETE FROM edit_seats WHERE tenant_id=OLD.tenant_id AND person_id=OLD.person_id;
    END IF;
    RETURN NULL;
END;
$$;
CREATE TRIGGER release_member_seat AFTER DELETE OR UPDATE OF role ON project_members FOR EACH ROW EXECUTE FUNCTION release_edit_seat();

CREATE OR REPLACE VIEW project_access AS
SELECT m.tenant_id, m.project_id, m.person_id, m.role, p.name,
    m.role IN ('owner','editor') AND (NOT m.restrict_phases OR coalesce(g.can_write,false))
    AND (sub.tenant_id IS NULL OR (sub.status='active' AND seat.person_id IS NOT NULL)) AS can_write
FROM project_members m
JOIN projects p ON (p.tenant_id,p.id)=(m.tenant_id,m.project_id)
LEFT JOIN phase_grants g ON (g.tenant_id,g.project_id,g.person_id,g.phase)=(m.tenant_id,m.project_id,m.person_id,p.phase)
LEFT JOIN company_subscriptions sub ON sub.tenant_id=m.tenant_id
LEFT JOIN edit_seats seat ON (seat.tenant_id,seat.person_id)=(m.tenant_id,m.person_id)
WHERE NOT m.restrict_phases OR g.phase IS NOT NULL;
