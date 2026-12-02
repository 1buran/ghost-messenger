package protocol

const (
	// ChatStreamID is the main chat message stream.
	ChatStreamID = "/ghost/chat/1.0.1"

	// FileStreamID is the file transfer stream.
	FileStreamID = "/ghost/file/1.0.0"

	// DeviceControlStreamID carries device control frames.
	DeviceControlStreamID = "/ghost/device/1.0.0"

	// PairingStreamID carries the account-device pairing exchange.
	PairingStreamID = "/ghost/pair/1.0.0"

	// SyncContactsStreamID carries the account contact snapshot to a device
	// joining the account.
	SyncContactsStreamID = "/ghost/sync/contacts/1.0.0"

	// BotProtocolID marks peers that serve the bot protocol.
	BotProtocolID = "/ghost/bot/1.0.1"
)
