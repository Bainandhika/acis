package authentication

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Bainandhika/acis/backend/internal/infrastructure/database"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type AuthRepository interface {
	FindByUserID(ctx context.Context, userID, email string) (*User, error)
	ProvisionUser(ctx context.Context, userID, email string, user *User) (*User, error)
	GetUserMemberships(ctx context.Context, userID, email string) ([]FamilyMembership, error)
	SeedDemoWorkspace(ctx context.Context, userID, email, name, username, role string) error
}

type authRepoImpl struct {
	db *database.AppDB
}

func NewRepository(db *database.AppDB) AuthRepository {
	return &authRepoImpl{db: db}
}

func (r *authRepoImpl) FindByUserID(ctx context.Context, userID, email string) (*User, error) {
	var user User
	err := r.db.WithUserContext(ctx, func(tx *sqlx.Tx) error {
		query := `SELECT id, username, name, avatar_url, created_at, updated_at FROM users WHERE id = $1`
		err := tx.GetContext(ctx, &user, query, userID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if user.ID == "" {
		return nil, nil
	}
	return &user, nil
}

func (r *authRepoImpl) ProvisionUser(ctx context.Context, userID, email string, user *User) (*User, error) {
	var provisioned User
	fallbackUsername := "user_"
	if len(user.ID) >= 8 {
		fallbackUsername += user.ID[:8]
	} else {
		fallbackUsername += user.ID
	}
	username := user.Username
	if username == "" {
		username = fallbackUsername
	}

	err := r.db.WithUserContext(ctx, func(tx *sqlx.Tx) error {
		query := `
			INSERT INTO users (id, name, username, avatar_url)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (id) DO UPDATE
			SET name = EXCLUDED.name,
			    avatar_url = COALESCE(EXCLUDED.avatar_url, users.avatar_url),
			    updated_at = CURRENT_TIMESTAMP
			RETURNING id, username, name, avatar_url, created_at, updated_at
		`
		return tx.GetContext(ctx, &provisioned, query, user.ID, user.Name, username, user.AvatarURL)
	})
	if err != nil {
		return nil, err
	}
	return &provisioned, nil
}

func (r *authRepoImpl) GetUserMemberships(ctx context.Context, userID, email string) ([]FamilyMembership, error) {
	var memberships []FamilyMembership
	err := r.db.WithUserContext(ctx, func(tx *sqlx.Tx) error {
		query := `
			SELECT fm.family_id, f.name AS family_name, fm.role
			FROM family_members fm
			JOIN families f ON fm.family_id = f.id
			WHERE fm.user_id = $1
			ORDER BY fm.joined_at ASC
		`
		return tx.SelectContext(ctx, &memberships, query, userID)
	})
	if err != nil {
		return nil, err
	}
	return memberships, nil
}

const (
	demoAdminUserID  = "a0000000-0000-0000-0000-000000000001"
	demoFamilyID     = "b0000000-0000-0000-0000-000000000001"
	demoFamilyCode   = "DEMO01"
	demoWalletFoodID = "d0000000-0000-0000-0000-000000000001"
	demoWalletHomeID = "d0000000-0000-0000-0000-000000000002"
)

// SeedDemoWorkspace idempotently provisions auth.users, user profile, a shared demo family,
// and two starter wallets with minimum_limit thresholds for local non-release evaluation.
func (r *authRepoImpl) SeedDemoWorkspace(ctx context.Context, userID, email, name, username, role string) error {
	adminDB := r.db.AdminDB()
	tx, err := adminDB.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	// Ensure demo admin exists first so families.created_by is always satisfied
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO auth.users (id, email) VALUES ($1, $2) ON CONFLICT (id) DO NOTHING`,
		demoAdminUserID, "admin@acis.local",
	); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO users (id, username, name) VALUES ($1, 'demo_admin', 'Admin Demo') ON CONFLICT (id) DO NOTHING`,
		demoAdminUserID,
	); err != nil {
		return err
	}

	// Ensure requested user exists in auth.users and public.users
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO auth.users (id, email) VALUES ($1, $2) ON CONFLICT (id) DO NOTHING`,
		userID, email,
	); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO users (id, username, name) VALUES ($1, $2, $3)
		 ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, updated_at = NOW()`,
		userID, username, name,
	); err != nil {
		return err
	}

	// Create shared demo family if absent
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO families (id, name, invite_code, wallet_counter, created_by)
		 VALUES ($1, 'Keluarga Demo ACIS', $2, 2, $3)
		 ON CONFLICT (id) DO NOTHING`,
		demoFamilyID, demoFamilyCode, demoAdminUserID,
	); err != nil {
		return err
	}

	// Upsert membership with requested role
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO family_members (id, family_id, user_id, role)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (family_id, user_id) DO UPDATE SET role = EXCLUDED.role`,
		uuid.NewString(), demoFamilyID, userID, role,
	); err != nil {
		return err
	}

	// Seed 2 starter wallets with active minimum_limit so low-balance alerts work out-of-the-box
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO wallets (id, short_id, family_id, name, description, initial_balance, current_balance, minimum_limit, created_by)
		 VALUES
		   ($1, 'DEMO01-1', $2, 'Kebutuhan Harian', 'Belanja rutin & dapur', 2500000.00, 2500000.00, 500000.00, $3),
		   ($4, 'DEMO01-2', $2, 'Dana Darurat', 'Cadangan keluarga', 5000000.00, 5000000.00, 1000000.00, $3)
		 ON CONFLICT (id) DO NOTHING`,
		demoWalletFoodID, demoFamilyID, demoAdminUserID, demoWalletHomeID,
	); err != nil {
		return err
	}

	return tx.Commit()
}
