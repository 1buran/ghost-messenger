package node

// NoticeTech is a technical status update for the UI (DHT, discovery, ...).
type NoticeTech struct {
	Text string
}

// NoticeError is a transport-level error for the UI.
type NoticeError struct {
	Text string
}
