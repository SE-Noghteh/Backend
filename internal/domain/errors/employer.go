package domainerrors

import "errors"

var (
	ErrStorageUnavailable = errors.New("file storage is unavailable")
	ErrInvalidUpload      = errors.New("invalid uploaded file")
)

var ErrEmployerWalletNotEmpty = errors.New("employer wallet balance must be zero to delete the account")
