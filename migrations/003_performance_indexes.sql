-- Migration: 003_performance_indexes.sql
-- Description: Composite and partial B-Tree indexes for sargable queries, outbox polling, and notifications.
-- +goose Up

CREATE INDEX IF NOT EXISTS idx_users_username ON public.users(username);
CREATE INDEX IF NOT EXISTS idx_family_members_user_family ON public.family_members(user_id, family_id);
CREATE INDEX IF NOT EXISTS idx_wallets_family_id ON public.wallets(family_id);
CREATE INDEX IF NOT EXISTS idx_transactions_wallet_id ON public.transactions(wallet_id);
CREATE INDEX IF NOT EXISTS idx_transactions_family_created_at ON public.transactions(family_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_proposals_wallet_status ON public.proposals(wallet_id, status);
CREATE INDEX IF NOT EXISTS idx_pending_notifications_poll ON public.pending_notifications(status, created_at);
CREATE INDEX IF NOT EXISTS idx_in_app_notifications_family_created ON public.in_app_notifications(family_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_in_app_notifications_family_unread ON public.in_app_notifications(family_id) WHERE is_read = FALSE;
