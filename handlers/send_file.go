package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/files"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/transfer"
	"github.com/1buran/ghost-messenger/types"
)

// maxFileStartBody bounds the JSON metadata request. The file body itself is
// streamed by a separate request.
const maxFileStartBody = 4 << 10

// fileMessages loads a stored FILE message for the send-file handlers and
// resolves the network peer ID of its contact.
type fileMessages interface {
	File(id string) (messages.Message, error)
	PeerID(id types.GhostID) types.PeerID
}

// fileCursor reads the transfer resume cursor.
type fileCursor interface {
	Load(key string) (int64, bool, error)
}

// fileSender starts an outgoing transfer from a stream.
type fileSender interface {
	Send(ctx context.Context, t transfer.Transfer, src transfer.Source) error
}

// SendFileStart validates an outgoing FILE descriptor and queues its message.
// The client chooses the ID so a retry can reuse the same transfer.
func SendFileStart(dispatcher *core.Dispatcher, contacts contactStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		var req struct {
			ID       string `json:"id"`
			TargetID string `json:"targetID"`
			Name     string `json:"name"`
			Size     int64  `json:"size"`
			MIME     string `json:"mime"`
			Caption  string `json:"caption"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxFileStartBody)
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid file request", http.StatusBadRequest)
			return
		}
		if !domain.IsUUID(req.ID) {
			http.Error(w, "file id is not a UUID", http.StatusBadRequest)
			return
		}
		to := types.GhostID(req.TargetID)
		if !contacts.Saved(to) {
			http.Error(w, "unknown contact", http.StatusBadRequest)
			return
		}
		if req.Size < 0 {
			http.Error(w, "file size is negative", http.StatusBadRequest)
			return
		}

		desc := &protocol.GhostFileTransfer{
			Name: req.Name,
			Size: uint64(req.Size),
			Mime: req.MIME,
		}
		if err := files.ValidateDescriptor(desc); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		dispatcher.Dispatch(messages.OutgoingFile{
			To:         to,
			ID:         req.ID,
			Descriptor: desc,
			Caption:    req.Caption,
		})
		writeJSON(w, http.StatusAccepted, map[string]string{"id": req.ID})
	}
}

// SendFileBody streams the request body into the outgoing transfer with PUT.
// The body must start at the last acknowledged offset; a retry repeats exactly
// that byte range and gets the current offset back in a 409 response.
//
// In the web client this is one long-lived request: the browser sends
// file.slice(offset) and reads the on-disk File in pieces, feeding the request
// body as it is consumed. The handler only sees a sequential r.Body and never
// gets a file path or handle, so the file is not materialized here; that
// streaming behavior is the browser's Blob/XHR contract, which this code
// relies on.
func SendFileBody(files fileMessages, cursor fileCursor, sender fileSender) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		id := r.URL.Query().Get("id")
		item, ok := loadFileMessage(w, r, files, id)
		if !ok {
			return
		}
		desc, err := fileDescriptor(item)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if desc.GetSize() > math.MaxInt64 {
			http.Error(w, "file size is too large", http.StatusBadRequest)
			return
		}

		size := int64(desc.GetSize()) //nolint:gosec // checked against MaxInt64 above
		start := cursorOffset(cursor, string(item.Peer), id, desc.GetSha256())
		if start < 0 || start > size {
			start = 0
		}

		if item.Status != messages.Delivered {
			writeJSON(w, http.StatusConflict, map[string]any{
				"status": item.Status.String(),
				"offset": start,
			})
			return
		}
		if start == size {
			writeJSON(w, http.StatusOK, map[string]any{"offset": start})
			return
		}

		offset, err := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
		if err != nil || offset != start {
			writeJSON(w, http.StatusConflict, map[string]any{"offset": start})
			return
		}
		if r.ContentLength >= 0 && r.ContentLength != size-start {
			writeJSON(w, http.StatusConflict, map[string]any{"offset": start})
			return
		}

		peerID, err := files.PeerID(item.Peer).Decode()
		if err != nil {
			http.Error(w, "failed to decode peer id", http.StatusInternalServerError)
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, size-start)
		t := transfer.Transfer{
			ID:      id,
			Peer:    peerID,
			PeerKey: string(item.Peer),
			Size:    size,
			SHA:     desc.GetSha256(),
		}
		// One long-lived request: the browser streams the file from disk as
		// this body; the sender reads it in transfer-sized chunks.
		if err := sender.Send(r.Context(), t, transfer.NewStreamSource(r.Body, start)); err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{
				"offset": cursorOffset(cursor, string(item.Peer), id, desc.GetSha256()),
				"error":  err.Error(),
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"offset": size})
	}
}

// loadFileMessage loads a stored FILE message by its UUID.
func loadFileMessage(w http.ResponseWriter, r *http.Request, files fileMessages, id string) (messages.Message, bool) {
	if !domain.IsUUID(id) {
		http.NotFound(w, r)
		return messages.Message{}, false
	}
	item, err := files.File(id)
	if err != nil {
		http.NotFound(w, r)
		return messages.Message{}, false
	}
	return item, true
}

// fileDescriptor decodes the FILE descriptor carried by a stored message.
func fileDescriptor(item messages.Message) (*protocol.GhostFileTransfer, error) {
	msg := new(protocol.GhostMessage)
	if err := proto.Unmarshal(item.Data, msg); err != nil {
		return nil, fmt.Errorf("failed to decode file message: %w", err)
	}
	if msg.GetType() != protocol.GhostMessage_FILE {
		return nil, errors.New("message is not a file transfer")
	}
	desc := new(protocol.GhostFileTransfer)
	if err := proto.Unmarshal(msg.GetBlob(), desc); err != nil {
		return nil, fmt.Errorf("failed to decode file descriptor: %w", err)
	}
	return desc, nil
}

// cursorOffset returns the last acknowledged offset, or zero when no cursor
// exists yet.
func cursorOffset(cursor fileCursor, peerKey, id string, sha []byte) int64 {
	off, ok, err := cursor.Load(transfer.Key(peerKey, id, sha))
	if err != nil || !ok {
		return 0
	}
	return off
}

// writeJSON writes one JSON response.
func writeJSON(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(value)
}
