-- ============================================================================
-- JanSahayak Strict Multi-Tenant & Role-Based RLS Policies (003)
-- Additive migration tightening Supabase PostgREST authorization rules.
-- ============================================================================

-- Ensure non-admin users cannot forge created_by_user_id / initiated_by_user_id
-- or insert rows targeting another owner's citizen record via direct Supabase REST.

DROP POLICY IF EXISTS "conversations_owner_or_admin" ON conversations;
CREATE POLICY "conversations_owner_or_admin" ON conversations
    FOR ALL USING (
        EXISTS (
            SELECT 1 FROM citizens c
            WHERE c.id = conversations.citizen_id
              AND (c.managed_by_user_id = auth.uid() OR COALESCE(auth.jwt()->'app_metadata'->>'role', '') = 'admin')
        )
    )
    WITH CHECK (
        (
            initiated_by_user_id = auth.uid()
            AND EXISTS (
                SELECT 1 FROM citizens c
                WHERE c.id = conversations.citizen_id
                  AND c.managed_by_user_id = auth.uid()
            )
        )
        OR COALESCE(auth.jwt()->'app_metadata'->>'role', '') = 'admin'
    );

DROP POLICY IF EXISTS "applications_owner_or_admin" ON applications;
CREATE POLICY "applications_owner_or_admin" ON applications
    FOR ALL USING (
        EXISTS (
            SELECT 1 FROM citizens c
            WHERE c.id = applications.citizen_id
              AND (c.managed_by_user_id = auth.uid() OR COALESCE(auth.jwt()->'app_metadata'->>'role', '') = 'admin')
        )
    )
    WITH CHECK (
        (
            created_by_user_id = auth.uid()
            AND EXISTS (
                SELECT 1 FROM citizens c
                WHERE c.id = applications.citizen_id
                  AND c.managed_by_user_id = auth.uid()
            )
        )
        OR COALESCE(auth.jwt()->'app_metadata'->>'role', '') = 'admin'
    );

-- Explicitly bind catalog read policies to authenticated & anon roles only (writes denied by RLS)
DROP POLICY IF EXISTS "schemes_read_active" ON schemes;
CREATE POLICY "schemes_read_active" ON schemes
    FOR SELECT TO authenticated, anon
    USING (is_active = TRUE);

DROP POLICY IF EXISTS "scheme_chunks_read_active" ON scheme_chunks;
CREATE POLICY "scheme_chunks_read_active" ON scheme_chunks
    FOR SELECT TO authenticated, anon
    USING (
        EXISTS (
            SELECT 1 FROM schemes s
            WHERE s.id = scheme_chunks.scheme_id AND s.is_active = TRUE
        )
    );
