-- Migration: 002_row_level_security.sql
-- Description: Multi-tenant PostgreSQL Row-Level Security (RLS) roles, helpers, and complete CRUD policies.
-- +goose Up

DO $$
BEGIN
   IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'authenticated') THEN
      CREATE ROLE authenticated NOLOGIN;
   END IF;
   IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'acis_app') THEN
      CREATE ROLE acis_app NOINHERIT NOBYPASSRLS LOGIN;
   END IF;
END $$;

GRANT authenticated TO acis_app;

GRANT USAGE ON SCHEMA public TO acis_app, authenticated;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO acis_app, authenticated;
GRANT USAGE ON ALL SEQUENCES IN SCHEMA public TO acis_app, authenticated;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
   GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO acis_app, authenticated;

-- SECURITY DEFINER avoids recursive RLS evaluation on family_members
CREATE OR REPLACE FUNCTION public.is_family_member(family_uuid UUID)
RETURNS BOOLEAN
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
   SELECT EXISTS (
      SELECT 1 FROM public.family_members fm
      WHERE fm.family_id = family_uuid AND fm.user_id = auth.uid()
   );
$$;

GRANT EXECUTE ON FUNCTION public.is_family_member(UUID) TO authenticated, acis_app;

-- users
ALTER TABLE public.users ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS users_select ON public.users;
CREATE POLICY users_select ON public.users FOR SELECT TO authenticated
   USING (true);
DROP POLICY IF EXISTS users_insert ON public.users;
CREATE POLICY users_insert ON public.users FOR INSERT TO authenticated
   WITH CHECK (id = auth.uid());
DROP POLICY IF EXISTS users_update ON public.users;
CREATE POLICY users_update ON public.users FOR UPDATE TO authenticated
   USING (id = auth.uid()) WITH CHECK (id = auth.uid());

-- families
ALTER TABLE public.families ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS families_select ON public.families;
CREATE POLICY families_select ON public.families FOR SELECT TO authenticated
   USING (created_by = auth.uid() OR public.is_family_member(id));
DROP POLICY IF EXISTS families_insert ON public.families;
CREATE POLICY families_insert ON public.families FOR INSERT TO authenticated
   WITH CHECK (created_by = auth.uid());
DROP POLICY IF EXISTS families_update ON public.families;
CREATE POLICY families_update ON public.families FOR UPDATE TO authenticated
   USING (created_by = auth.uid() OR public.is_family_member(id))
   WITH CHECK (created_by = auth.uid() OR public.is_family_member(id));

-- family_members
ALTER TABLE public.family_members ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS family_members_select ON public.family_members;
CREATE POLICY family_members_select ON public.family_members FOR SELECT TO authenticated
   USING (user_id = auth.uid() OR public.is_family_member(family_id));
DROP POLICY IF EXISTS family_members_insert ON public.family_members;
CREATE POLICY family_members_insert ON public.family_members FOR INSERT TO authenticated
   WITH CHECK (user_id = auth.uid());
DROP POLICY IF EXISTS family_members_delete ON public.family_members;
CREATE POLICY family_members_delete ON public.family_members FOR DELETE TO authenticated
   USING (user_id = auth.uid() OR public.is_family_member(family_id));

-- wallets
ALTER TABLE public.wallets ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS wallets_select ON public.wallets;
CREATE POLICY wallets_select ON public.wallets FOR SELECT TO authenticated
   USING (public.is_family_member(family_id));
DROP POLICY IF EXISTS wallets_insert ON public.wallets;
CREATE POLICY wallets_insert ON public.wallets FOR INSERT TO authenticated
   WITH CHECK (public.is_family_member(family_id));
DROP POLICY IF EXISTS wallets_update ON public.wallets;
CREATE POLICY wallets_update ON public.wallets FOR UPDATE TO authenticated
   USING (public.is_family_member(family_id)) WITH CHECK (public.is_family_member(family_id));
DROP POLICY IF EXISTS wallets_delete ON public.wallets;
CREATE POLICY wallets_delete ON public.wallets FOR DELETE TO authenticated
   USING (public.is_family_member(family_id));

-- transactions
ALTER TABLE public.transactions ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS transactions_select ON public.transactions;
CREATE POLICY transactions_select ON public.transactions FOR SELECT TO authenticated
   USING (public.is_family_member(family_id));
DROP POLICY IF EXISTS transactions_insert ON public.transactions;
CREATE POLICY transactions_insert ON public.transactions FOR INSERT TO authenticated
   WITH CHECK (public.is_family_member(family_id) AND created_by = auth.uid());
DROP POLICY IF EXISTS transactions_update ON public.transactions;
CREATE POLICY transactions_update ON public.transactions FOR UPDATE TO authenticated
   USING (public.is_family_member(family_id)) WITH CHECK (public.is_family_member(family_id));
DROP POLICY IF EXISTS transactions_delete ON public.transactions;
CREATE POLICY transactions_delete ON public.transactions FOR DELETE TO authenticated
   USING (public.is_family_member(family_id));

-- proposals
ALTER TABLE public.proposals ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS proposals_select ON public.proposals;
CREATE POLICY proposals_select ON public.proposals FOR SELECT TO authenticated
   USING (public.is_family_member((SELECT w.family_id FROM public.wallets w WHERE w.id = proposals.wallet_id)));
DROP POLICY IF EXISTS proposals_insert ON public.proposals;
CREATE POLICY proposals_insert ON public.proposals FOR INSERT TO authenticated
   WITH CHECK (public.is_family_member((SELECT w.family_id FROM public.wallets w WHERE w.id = proposals.wallet_id)));
DROP POLICY IF EXISTS proposals_update ON public.proposals;
CREATE POLICY proposals_update ON public.proposals FOR UPDATE TO authenticated
   USING (public.is_family_member((SELECT w.family_id FROM public.wallets w WHERE w.id = proposals.wallet_id)))
   WITH CHECK (public.is_family_member((SELECT w.family_id FROM public.wallets w WHERE w.id = proposals.wallet_id)));
DROP POLICY IF EXISTS proposals_delete ON public.proposals;
CREATE POLICY proposals_delete ON public.proposals FOR DELETE TO authenticated
   USING (public.is_family_member((SELECT w.family_id FROM public.wallets w WHERE w.id = proposals.wallet_id)));

-- pending_notifications (Outbox inserted within user RLS transactions, consumed by adminDB worker)
ALTER TABLE public.pending_notifications ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS pending_notifications_insert ON public.pending_notifications;
CREATE POLICY pending_notifications_insert ON public.pending_notifications FOR INSERT TO authenticated
   WITH CHECK (true);

-- in_app_notifications (Managed by worker via adminDB, scoped to family for reads/updates)
ALTER TABLE public.in_app_notifications ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS in_app_notifications_select ON public.in_app_notifications;
CREATE POLICY in_app_notifications_select ON public.in_app_notifications FOR SELECT TO authenticated
   USING (public.is_family_member(family_id));
DROP POLICY IF EXISTS in_app_notifications_update ON public.in_app_notifications;
CREATE POLICY in_app_notifications_update ON public.in_app_notifications FOR UPDATE TO authenticated
   USING (public.is_family_member(family_id)) WITH CHECK (public.is_family_member(family_id));
