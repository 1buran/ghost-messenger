package protocol

const (
	// ChatStreamID is the main chat message stream.
	ChatStreamID = "/ghost/chat/1.0.1"

	// BotProtocolID marks peers that serve the typed bot protocol.
	BotProtocolID = "/ghost/bot/2.0.0"

	// FileStreamID is the file transfer stream.
	FileStreamID = "/ghost/file/1.0.0"

	// DeviceControlStreamID carries device control frames.
	DeviceControlStreamID = "/ghost/device/1.0.0"

	// PairDevicesStreamID carries the account-device pairing exchange.
	PairDevicesStreamID = "/ghost/pair/devices/1.0.0"

	// PairContactsStreamID carries the post-pairing contacts bootstrap.
	PairContactsStreamID = "/ghost/pair/contacts/1.0.0"

	// SyncContactsStreamID carries steady-state contact frames between account devices.
	SyncContactsStreamID = "/ghost/sync/contacts/2.0.0"

	// SyncCertsStreamID carries additive, update-only device certificate deltas
	// between account devices. Revocation and removal are handled by the signed
	// device list and nodes sync streams.
	SyncCertsStreamID = "/ghost/sync/certs/1.0.0"

	// SyncNodesStreamID carries the master-owned account node list.
	SyncNodesStreamID = "/ghost/sync/nodes/1.0.0"

	// SyncMessagesStreamID carries conversation history frames between replicas.
	SyncMessagesStreamID = "/ghost/sync/messages/1.0.0"
	// SyncNoticeStreamID carries lightweight history-change notices between
	// devices of the same account.
	SyncNoticeStreamID = "/ghost/sync/notify/1.0.0"
)
