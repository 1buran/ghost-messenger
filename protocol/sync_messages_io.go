package protocol

import "io"

// ReadSyncMessagesRequest reads one messages sync request frame.
func ReadSyncMessagesRequest(r io.Reader) (*SyncMessagesRequest, error) {
	request := new(SyncMessagesRequest)
	if err := ReadProto(r, request, MaxMessageSize); err != nil {
		return nil, err
	}
	return request, nil
}

// WriteSyncMessagesResponse writes one messages sync response frame.
func WriteSyncMessagesResponse(w io.Writer, response *SyncMessagesResponse) (int, error) {
	return WriteProto(w, response, MaxMessageSize)
}

// ReadSyncMessagesResponse reads one messages sync response frame.
func ReadSyncMessagesResponse(r io.Reader) (*SyncMessagesResponse, error) {
	response := new(SyncMessagesResponse)
	if err := ReadProto(r, response, MaxMessageSize); err != nil {
		return nil, err
	}
	return response, nil
}

// WriteSyncMessagesRequest writes one messages sync request frame.
func WriteSyncMessagesRequest(w io.Writer, request *SyncMessagesRequest) (int, error) {
	return WriteProto(w, request, MaxMessageSize)
}
