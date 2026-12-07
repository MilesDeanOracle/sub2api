package service

import (
	"context"
	"errors"
)

type accountMaintenanceAccountReader struct {
	admin AdminService
}

// NewAccountMaintenanceAccountReader adapts the admin account service to the
// narrow read port used by account maintenance.
func NewAccountMaintenanceAccountReader(admin AdminService) AccountMaintenanceAccountReader {
	return &accountMaintenanceAccountReader{admin: admin}
}

func (r *accountMaintenanceAccountReader) GetAccount(ctx context.Context, id int64) (*Account, error) {
	return r.admin.GetAccount(ctx, id)
}

func (r *accountMaintenanceAccountReader) ListAccounts(ctx context.Context, page, pageSize int, platform, accountType, status, search string, groupID int64, privacyMode, sortBy, sortOrder string) ([]Account, int64, error) {
	return r.admin.ListAccounts(ctx, page, pageSize, platform, accountType, status, search, groupID, privacyMode, sortBy, sortOrder)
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
