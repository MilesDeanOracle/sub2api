package service

import (
	"context"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
)

// accountMaintenanceAccountLister is the optional repository capability behind the
// maintenance table: a paged account list with blacklist exclusion plus the
// blacklist dialog options. Kept narrow so the large AccountRepository interface
// and its hand-written stubs stay untouched.
type accountMaintenanceAccountLister interface {
	ListForMaintenance(ctx context.Context, params pagination.PaginationParams, platform, search string, groupID int64, onlyAccountIDs, excludeAccountIDs, excludeGroupIDs []int64) ([]Account, int64, error)
	ListMaintenanceBlacklistOptions(ctx context.Context) (*AccountMaintenanceBlacklistOptions, error)
}

type accountMaintenanceAccountReader struct {
	admin AdminService
	repo  AccountRepository
}

// NewAccountMaintenanceAccountReader adapts the admin account service and the
// account repository to the narrow read port used by account maintenance.
func NewAccountMaintenanceAccountReader(admin AdminService, repo AccountRepository) AccountMaintenanceAccountReader {
	return &accountMaintenanceAccountReader{admin: admin, repo: repo}
}

func (r *accountMaintenanceAccountReader) GetAccount(ctx context.Context, id int64) (*Account, error) {
	return r.admin.GetAccount(ctx, id)
}

func (r *accountMaintenanceAccountReader) ListAccountsForMaintenance(ctx context.Context, params AccountMaintenanceListParams, onlyAccountIDs []int64, blacklist AccountMaintenanceBlacklist) ([]Account, int64, error) {
	if params.GroupID > 0 {
		// Keep the admin account list's simple-mode guard on the group filter.
		if err := r.admin.ValidateAccountGroupBindings(ctx, []int64{params.GroupID}); err != nil {
			return nil, 0, err
		}
	}
	lister, err := r.lister()
	if err != nil {
		return nil, 0, err
	}
	return lister.ListForMaintenance(ctx, pagination.PaginationParams{
		Page:      params.Page,
		PageSize:  params.PageSize,
		SortBy:    "name",
		SortOrder: "asc",
	}, params.Platform, params.Search, params.GroupID, onlyAccountIDs, blacklist.AccountIDs, blacklist.GroupIDs)
}

func (r *accountMaintenanceAccountReader) BlacklistOptions(ctx context.Context) (*AccountMaintenanceBlacklistOptions, error) {
	lister, err := r.lister()
	if err != nil {
		return nil, err
	}
	return lister.ListMaintenanceBlacklistOptions(ctx)
}

func (r *accountMaintenanceAccountReader) lister() (accountMaintenanceAccountLister, error) {
	lister, ok := r.repo.(accountMaintenanceAccountLister)
	if !ok {
		return nil, errors.New("account repository does not support account maintenance queries")
	}
	return lister, nil
}

// accountMaintenanceSettingStore adapts the shared settings table to the narrow
// key-value port used by the account maintenance blacklist.
type accountMaintenanceSettingStore struct {
	repo SettingRepository
}

func NewAccountMaintenanceSettingStore(repo SettingRepository) AccountMaintenanceSettingStore {
	return &accountMaintenanceSettingStore{repo: repo}
}

func (s *accountMaintenanceSettingStore) GetValue(ctx context.Context, key string) (string, error) {
	if s == nil || s.repo == nil {
		return "", ErrSettingNotFound
	}
	return s.repo.GetValue(ctx, key)
}

func (s *accountMaintenanceSettingStore) Set(ctx context.Context, key, value string) error {
	if s == nil || s.repo == nil {
		return errors.New("setting repository is not configured")
	}
	return s.repo.Set(ctx, key, value)
}

type accountModelMappingUpdater interface {
	UpdateModelMapping(ctx context.Context, accountID int64, mapping map[string]string) error
}

type accountMaintenanceModelMappingWriter struct {
	repo AccountRepository
}

// NewAccountMaintenanceModelMappingWriter exposes the repository's narrow
// model_mapping update without expanding the large AccountRepository interface.
func NewAccountMaintenanceModelMappingWriter(repo AccountRepository) AccountMaintenanceModelMappingWriter {
	return &accountMaintenanceModelMappingWriter{repo: repo}
}

func (w *accountMaintenanceModelMappingWriter) UpdateModelMapping(ctx context.Context, accountID int64, mapping map[string]string) error {
	if w == nil || w.repo == nil {
		return errors.New("account repository is not configured")
	}
	updater, ok := w.repo.(accountModelMappingUpdater)
	if !ok {
		return errors.New("account repository does not support model mapping updates")
	}
	return updater.UpdateModelMapping(ctx, accountID, mapping)
}
