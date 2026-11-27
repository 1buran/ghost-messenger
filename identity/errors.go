package identity

import "errors"

var (
	// ErrCertBody reports a device certificate without a body.
	ErrCertBody = errors.New("device cert body is missing")
	// ErrCertSignature reports an invalid account-key signature over a device certificate.
	ErrCertSignature = errors.New("device cert signature verification failed")
	// ErrCertAccount reports an account ID that does not match the account public key.
	ErrCertAccount = errors.New("device cert account id mismatch")
	// ErrDeviceNameTooLong reports a device name that exceeds the certificate limit.
	ErrDeviceNameTooLong = errors.New("device name is too long")
	// ErrNoDeviceEntry reports a cert-less message whose device is unknown.
	ErrNoDeviceEntry = errors.New("device entry is missing")
	// ErrAccountMismatch reports a device certificate issued by another account.
	ErrAccountMismatch = errors.New("device cert does not match the account")
	// ErrSenderMismatch reports a sender ID that does not match the account.
	ErrSenderMismatch = errors.New("sender id does not match the account")
	// ErrTransportMismatch reports a device certificate that does not match the transport peer.
	ErrTransportMismatch = errors.New("device cert does not match the transport peer")
)
