package family

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"time"

	"github.com/Bainandhika/acis/backend/internal/infrastructure/database"
	"github.com/Bainandhika/acis/backend/internal/infrastructure/middleware"
	"github.com/Bainandhika/acis/backend/internal/shared/cache"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

const walletsCacheTTL = 5 * time.Minute

// WalletsCacheKey returns the Redis Cache-Aside key for a family's wallet list.
func WalletsCacheKey(familyID string) string {
	return fmt.Sprintf("cache:family_wallets:%s", familyID)
}

type FamilyService interface {
	CreateFamily(ctx context.Context, userID, name string) (*FamilyDTO, error)
	JoinFamily(ctx context.Context, userID, inviteCode string) (*FamilyDTO, error)
	GetMyFamily(ctx context.Context, userID string) (*FamilyDTO, error)
	UpdateFamilySettings(ctx context.Context, familyID string, req UpdateFamilySettingsReq) error
	UpdateFamilyName(ctx context.Context, familyID string, name string) error
	CreateWallet(ctx context.Context, userID, familyID string, req CreateWalletReq) (*WalletDTO, error)
	UpdateWallet(ctx context.Context, walletID, familyID string, req UpdateWalletReq) (*WalletDTO, error)
	DeleteWallet(ctx context.Context, walletID, familyID string) error
	GetWallets(ctx context.Context, familyID string) ([]WalletDTO, error)
	GetMembers(ctx context.Context, familyID string) ([]FamilyMemberDTO, error)
	RemoveMember(ctx context.Context, requesterUserID, memberID, familyID string) error
}

type familyService struct {
	repo       FamilyRepository
	db         *database.AppDB
	redisCache *cache.RedisCache
}

func NewService(repo FamilyRepository, db *database.AppDB, redisCache *cache.RedisCache) FamilyService {
	return &familyService{
		repo:       repo,
		db:         db,
		redisCache: redisCache,
	}
}

func (s *familyService) CreateFamily(ctx context.Context, userID, name string) (*FamilyDTO, error) {
	existing, err := s.repo.FindFamilyByUserID(ctx, userID)
	if err != nil {
		return nil, errors.New("failed to check existing family membership")
	}
	if existing != nil {
		return nil, errors.New("user is already a member of a family")
	}

	inviteCode, err := generateInviteCode()
	if err != nil {
		return nil, errors.New("failed to generate invite code")
	}

	fam := &Family{
		ID:            uuid.NewString(),
		Name:          name,
		InviteCode:    inviteCode,
		WalletCounter: 0,
		CreatedBy:     &userID,
	}

	err = s.db.WithUserContext(ctx, func(tx *sqlx.Tx) error {
		if err := s.repo.CreateFamily(ctx, tx, fam); err != nil {
			return fmt.Errorf("failed to create family record: %w", err)
		}

		member := &FamilyMember{
			ID:       uuid.NewString(),
			FamilyID: fam.ID,
			UserID:   userID,
			Role:     "admin",
		}
		if err := s.repo.AddMember(ctx, tx, member); err != nil {
			return fmt.Errorf("failed to add admin family member: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	if s.redisCache != nil {
		s.redisCache.Delete(ctx, middleware.MemberContextCacheKey(userID))
	}

	return &FamilyDTO{
		ID:            fam.ID,
		Name:          fam.Name,
		InviteCode:    fam.InviteCode,
		WalletCounter: fam.WalletCounter,
		CreatedBy:     fam.CreatedBy,
		CreatedAt:     fam.CreatedAt,
	}, nil
}

func (s *familyService) JoinFamily(ctx context.Context, userID, inviteCode string) (*FamilyDTO, error) {
	existing, err := s.repo.FindFamilyByUserID(ctx, userID)
	if err != nil {
		return nil, errors.New("failed to check existing family membership")
	}
	if existing != nil {
		return nil, errors.New("user is already a member of a family")
	}

	fam, err := s.repo.FindByInviteCode(ctx, inviteCode)
	if err != nil || fam == nil {
		return nil, errors.New("invalid invite code")
	}

	member := &FamilyMember{
		ID:       uuid.NewString(),
		FamilyID: fam.ID,
		UserID:   userID,
		Role:     "member",
	}
	err = s.db.WithUserContext(ctx, func(tx *sqlx.Tx) error {
		return s.repo.AddMember(ctx, tx, member)
	})
	if err != nil {
		return nil, errors.New("failed to join family")
	}

	if s.redisCache != nil {
		s.redisCache.Delete(ctx, middleware.MemberContextCacheKey(userID))
	}

	return &FamilyDTO{
		ID:            fam.ID,
		Name:          fam.Name,
		InviteCode:    fam.InviteCode,
		WalletCounter: fam.WalletCounter,
		CreatedBy:     fam.CreatedBy,
		CreatedAt:     fam.CreatedAt,
	}, nil
}

func (s *familyService) GetMyFamily(ctx context.Context, userID string) (*FamilyDTO, error) {
	fam, err := s.repo.FindFamilyByUserID(ctx, userID)
	if err != nil {
		return nil, errors.New("failed to query family membership")
	}
	if fam == nil {
		return nil, nil
	}

	members, err := s.repo.GetMembers(ctx, fam.ID)
	if err != nil {
		return nil, errors.New("failed to fetch family members")
	}

	var memberDTOs []FamilyMemberDTO
	for _, m := range members {
		userName := ""
		if m.UserName != nil {
			userName = *m.UserName
		}
		memberDTOs = append(memberDTOs, FamilyMemberDTO{
			ID:       m.ID,
			UserID:   m.UserID,
			UserName: userName,
			Role:     m.Role,
			JoinedAt: m.JoinedAt,
		})
	}

	return &FamilyDTO{
		ID:            fam.ID,
		Name:          fam.Name,
		InviteCode:    fam.InviteCode,
		WalletCounter: fam.WalletCounter,
		CreatedBy:     fam.CreatedBy,
		Members:       memberDTOs,
		CreatedAt:     fam.CreatedAt,
	}, nil
}

func (s *familyService) UpdateFamilySettings(ctx context.Context, familyID string, req UpdateFamilySettingsReq) error {
	return nil
}

func (s *familyService) UpdateFamilyName(ctx context.Context, familyID string, name string) error {
	if name == "" {
		return errors.New("family name cannot be empty")
	}
	return s.repo.UpdateFamilyName(ctx, familyID, name)
}

func (s *familyService) GetMembers(ctx context.Context, familyID string) ([]FamilyMemberDTO, error) {
	members, err := s.repo.GetMembers(ctx, familyID)
	if err != nil {
		return nil, errors.New("failed to fetch members")
	}
	var dtos []FamilyMemberDTO
	for _, m := range members {
		userName := ""
		if m.UserName != nil {
			userName = *m.UserName
		}
		dtos = append(dtos, FamilyMemberDTO{
			ID:       m.ID,
			UserID:   m.UserID,
			UserName: userName,
			Role:     m.Role,
			JoinedAt: m.JoinedAt,
		})
	}
	return dtos, nil
}

func (s *familyService) CreateWallet(ctx context.Context, userID, familyID string, req CreateWalletReq) (*WalletDTO, error) {
	counter, err := s.repo.IncrementWalletCounter(ctx, familyID)
	if err != nil {
		slog.Error("Failed to increment wallet counter", slog.Any("error", err))
		return nil, errors.New("failed to generate wallet sequence")
	}

	fam, err := s.repo.FindFamilyByID(ctx, familyID)
	if err != nil || fam == nil {
		return nil, errors.New("family not found")
	}
	if req.InitialBalance < 0 {
		return nil, errors.New("wallet balance cannot be negative")
	}

	shortID := fmt.Sprintf("%s-%d", fam.InviteCode, counter)

	wallet := &Wallet{
		ID:             uuid.NewString(),
		ShortID:        shortID,
		FamilyID:       familyID,
		Name:           req.Name,
		Description:    req.Description,
		InitialBalance: req.InitialBalance,
		CurrentBalance: req.InitialBalance,
		MinimumLimit:   req.MinimumLimit,
		CreatedBy:      &userID,
	}

	if err := s.repo.CreateWallet(ctx, wallet); err != nil {
		slog.Error("Failed to create wallet", slog.Any("error", err))
		return nil, errors.New("failed to create wallet")
	}

	if s.redisCache != nil {
		s.redisCache.Delete(ctx, WalletsCacheKey(familyID))
	}

	return &WalletDTO{
		ID:             wallet.ID,
		ShortID:        wallet.ShortID,
		FamilyID:       wallet.FamilyID,
		Name:           wallet.Name,
		Description:    wallet.Description,
		InitialBalance: wallet.InitialBalance,
		CurrentBalance: wallet.CurrentBalance,
		MinimumLimit:   wallet.MinimumLimit,
		CreatedAt:      wallet.CreatedAt,
	}, nil
}

func (s *familyService) UpdateWallet(ctx context.Context, walletID, familyID string, req UpdateWalletReq) (*WalletDTO, error) {
	wallet, err := s.repo.GetWalletByID(ctx, walletID)
	if err != nil || wallet == nil {
		return nil, errors.New("wallet not found")
	}
	if wallet.FamilyID != familyID {
		return nil, errors.New("unauthorized wallet update")
	}
	if req.CurrentBalance < 0 {
		return nil, errors.New("wallet balance cannot be negative")
	}

	if err := s.repo.UpdateWallet(ctx, walletID, req.Name, req.Description, req.CurrentBalance, req.MinimumLimit); err != nil {
		slog.Error("Failed to update wallet", slog.Any("error", err))
		return nil, errors.New("failed to update wallet")
	}

	if s.redisCache != nil {
		s.redisCache.Delete(ctx, WalletsCacheKey(familyID))
	}

	updated, err := s.repo.GetWalletByID(ctx, walletID)
	if err != nil || updated == nil {
		return nil, errors.New("failed to retrieve updated wallet")
	}

	return &WalletDTO{
		ID:             updated.ID,
		ShortID:        updated.ShortID,
		FamilyID:       updated.FamilyID,
		Name:           updated.Name,
		Description:    updated.Description,
		InitialBalance: updated.InitialBalance,
		CurrentBalance: updated.CurrentBalance,
		MinimumLimit:   updated.MinimumLimit,
		CreatedAt:      updated.CreatedAt,
	}, nil
}

func (s *familyService) DeleteWallet(ctx context.Context, walletID, familyID string) error {
	wallet, err := s.repo.GetWalletByID(ctx, walletID)
	if err != nil || wallet == nil {
		return errors.New("wallet not found")
	}
	if wallet.FamilyID != familyID {
		return errors.New("unauthorized wallet delete")
	}

	if err := s.repo.DeleteWallet(ctx, walletID, familyID); err != nil {
		return err
	}
	if s.redisCache != nil {
		s.redisCache.Delete(ctx, WalletsCacheKey(familyID))
	}
	return nil
}

func (s *familyService) GetWallets(ctx context.Context, familyID string) ([]WalletDTO, error) {
	cacheKey := WalletsCacheKey(familyID)
	var cached []WalletDTO
	if s.redisCache != nil && s.redisCache.GetJSON(ctx, "family_wallets", cacheKey, &cached) {
		return cached, nil
	}

	wallets, err := s.repo.GetWalletsByFamilyID(ctx, familyID)
	if err != nil {
		return nil, errors.New("failed to fetch wallets")
	}

	dtos := make([]WalletDTO, 0, len(wallets))
	for _, w := range wallets {
		dtos = append(dtos, WalletDTO{
			ID:             w.ID,
			ShortID:        w.ShortID,
			FamilyID:       w.FamilyID,
			Name:           w.Name,
			Description:    w.Description,
			InitialBalance: w.InitialBalance,
			CurrentBalance: w.CurrentBalance,
			MinimumLimit:   w.MinimumLimit,
			CreatedAt:      w.CreatedAt,
		})
	}

	if s.redisCache != nil {
		s.redisCache.SetJSON(ctx, "family_wallets", cacheKey, dtos, walletsCacheTTL)
	}
	return dtos, nil
}

func (s *familyService) RemoveMember(ctx context.Context, requesterUserID, memberID, familyID string) error {
	member, err := s.repo.FindMemberByID(ctx, memberID)
	if err != nil {
		return err
	}
	if member == nil {
		return errors.New("member not found")
	}

	if member.FamilyID != familyID {
		return errors.New("unauthorized member deletion")
	}

	if member.UserID == requesterUserID {
		return errors.New("cannot remove yourself from the family")
	}

	if member.Role == "admin" {
		members, err := s.repo.GetMembers(ctx, familyID)
		if err != nil {
			return err
		}
		adminCount := 0
		for _, m := range members {
			if m.Role == "admin" {
				adminCount++
			}
		}
		if adminCount <= 1 {
			return errors.New("cannot remove the last admin of the family")
		}
	}

	if err := s.repo.RemoveMember(ctx, memberID, familyID); err != nil {
		return err
	}
	if s.redisCache != nil {
		s.redisCache.Delete(ctx, middleware.MemberContextCacheKey(member.UserID))
	}
	return nil
}

func generateInviteCode() (string, error) {
	const charset = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, 6)
	for i := range b {
		num, err := rand.Int(rand.Reader, big.NewInt(int64(len(charset))))
		if err != nil {
			return "", err
		}
		b[i] = charset[num.Int64()]
	}
	return string(b), nil
}
