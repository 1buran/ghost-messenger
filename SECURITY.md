# Security model

Ghost Messenger is a decentralized 1:1 messenger built on libp2p. This document
describes the cryptographic building blocks, what the core guarantees, what it
does not guarantee, and the security requirements for integrating file transfer.

It covers the Go core in this repository. The Android app, its WebView, the
private F-Droid repository and the SDK are separate repositories and are not
covered here.

In one sentence: the core guarantees that messages are authentic and unmodified,
that they come from the PeerID they claim, that conversation data from unknown
peers is dropped, that file bytes match the signed whole-file hash, and that
streams are encrypted and authenticated by libp2p. It does not guarantee
confidentiality from the recipient, at-rest encryption, anonymity, anti-replay,
or safety of received content.

## Trust boundaries

Trusted:

- the local process and the operating system;
- the local BadgerDB directory and the files directory;
- the compiled binary and its dependencies.

Untrusted:

- the network and any relay or DHT node;
- a remote peer, including a saved contact: a contact is consent to communicate,
  not a statement that the peer is trustworthy;
- content received from a peer: messages, file names, metadata and file bytes.

libp2p is trusted to authenticate the remote peer and protect the stream in
transit. Application signatures are defense-in-depth for messages and file
transfers; they do not replace local validation.

## Identity

- On first start `node.LoadOrCreateKey` generates an Ed25519 key with
  `crypto.GenerateEd25519Key(rand.Reader)`.
- The key is marshaled with `crypto.MarshalPrivateKey` and stored in BadgerDB
  under `ghost.key`. It is **not encrypted at rest** (see the TODO in
  `node/key.go`).
- The libp2p PeerID is derived from the public key. `GhostID` is the base58
  PeerID string; contacts store the mapping between the two.
- There is no key rotation or recovery. Losing the database, or a read error
  that falls through to key generation, changes the identity and every contact
  loses the old peer.

## Transport

- go-libp2p v0.49.0 (`go.mod`).
- `node.NewHost` listens on TCP and QUIC v1 and uses the libp2p default security
  chain: TLS 1.3 and Noise, with TLS listed first. The negotiated security
  protocol and cipher suite are libp2p defaults; QUIC uses TLS 1.3.
- TCP uses the default muxer (yamux). QUIC provides its own streams.
- This gives an authenticated, encrypted, integrity-protected stream between two
  PeerIDs. A network observer cannot read or modify the stream without breaking
  the transport cryptography.
- The transport authenticates the peer, not the content. A remote peer can send
  any content it wants.

## Messages

A `GhostMessage` is a protobuf payload with `type`, `id` (UUID), `sender_id`,
`text`, `timestamp` and `blob`.

It is sent as a 4-byte big-endian length prefix followed by an `Envelope`:

```proto
message Envelope {
  bytes payload = 1;
  bytes sign = 2;
}
```

- `sign` is the sender's signature over `payload`.
- With the generated identity the algorithm is Ed25519 (libp2p `PrivKey.Sign`);
  the signature is 64 bytes.
- The length prefix is **not signed**. The signature covers the protobuf payload
  only.
- The message stream is `/ghost/chat/1.0.1`.

`protocol.ReadIncoming`, used by `node.GhostMessageStreamHandler`, does in order:

1. reads the length prefix and the declared number of body bytes;
2. unmarshals `Envelope` and `GhostMessage`;
3. checks `sender_id` against the authenticated peer ID through
   `contacts.PeerAddressMatch`;
4. extracts the public key from the peer ID and verifies `sign` over `payload`.

Only after that does `node.GhostMessageStreamHandler` check the UUID and apply
the contact policy, and `messages.Router` repeats the contact policy before
handling the type.

`protocol.AllowedFromUnknown` allows only MEET*, SPEC and ACK from a peer that is
not a saved contact. Conversation data (TEXT, HTML, IMAGE, FORWARD, FILE, ...)
is dropped from unknown peers.

### What message signing guarantees

- Authenticity: a message dispatched by the core was signed by the key behind
  `sender_id`.
- Integrity: a modified payload fails verification.
- Sender binding: `sender_id` must match the PeerID that authenticated the
  libp2p stream, so a peer cannot claim another sender.
- Transport protection: message bytes are encrypted and authenticated by
  libp2p.
- Authorship is publicly verifiable from the signed payload and the sender's
  public key. Ed25519 signatures are non-repudiable.

### What message signing does not guarantee

- Confidentiality from the recipient: the recipient sees the content.
- Application-layer end-to-end encryption independent of libp2p: the payload is
  protected by the transport in transit and is stored in plaintext.
- Freshness or anti-replay: there is no nonce and no timestamp validation. A
  recorded signed message can be replayed. Storage rejects a duplicate message
  ID, but a replay can still reach the dispatcher, ACK path and UI handlers;
  handlers are expected to be idempotent.
- Protection from a compromised identity key: its holder can sign as the peer.
- Protection from a malicious contact: a signature proves authorship, not
  intent.
- Metadata privacy: PeerIDs, addresses, timestamps, message sizes and traffic
  patterns are visible to peers and the network.
- At-rest security: messages and the private key are stored unencrypted; device
  encryption and OS sandboxing are the boundary.
- Forward secrecy for stored messages: transport sessions may have forward
  secrecy, but old signed messages remain readable and verifiable if storage is
  compromised.

## File transfer

A file transfer starts with a `FILE` `GhostMessage` (type 19). Its blob is a
`GhostFileTransfer` with `name`, `size`, `mime` and an optional `sha256`. The
whole `GhostMessage` payload, including this blob, is covered by the envelope
signature. A sender that can hash the whole file includes the SHA-256; a
streaming sender may omit it and rely on the per-chunk SHA-256 and the total
size.

The transfer uses `/ghost/file/1.0.0` with 4-byte length-prefixed protobuf
frames:

- `GhostFileChunk{file_id, offset, data, sha256}` from sender to receiver;
- `GhostFileTransferControl{file_id, offset, type}` from receiver to sender.

The receiver:

1. reads the first chunk and takes its `file_id`;
2. resolves the file transfer with `Repo.Find`; the implementation must return
   only file transfers from saved contacts;
3. applies `t.configure()` and `t.validate()`;
4. requires `t.Peer == stream.Conn().RemotePeer()`;
5. only then creates `Path + ".part"`.

For each chunk the receiver checks `file_id`, the offset bounds, the end against
`t.Size`, and the chunk SHA-256 before writing. Duplicate or old chunks are
acknowledged without rewriting; a gap triggers RESUME. The running SHA-256 is
updated with every accepted chunk. Before renaming `.part`, `complete` compares
it with `t.SHA` when the signed descriptor carries one; an empty SHA skips the
whole-file comparison. A mismatch closes and removes `.part`, resets the cursor
and sends ERROR.

On resume the cursor gives the acknowledged offset; it is keyed by the
whole-file SHA when present and by the FILE message ID otherwise. The receiver
re-hashes the existing `.part` prefix and continues.

Bounds: frames are capped at 8 MiB, the sender's chunk size at 4 MiB, the sender
window at 32 chunks, and each frame has a 5-minute read/write deadline. The
libp2p resource manager and connection manager bound transport resources.

### What file transfer guarantees

- The FILE message is authentic and integrity-protected by the message signature.
- When the descriptor carries a whole-file SHA-256, it commits to every byte.
- Chunks only come from the peer that sent the FILE message: a different peer
  cannot pass the peer check and cannot inject into the authenticated stream.
- Chunk SHA-256 catches corruption and resume divergence early.
- When the descriptor carries a whole-file SHA-256, the final file is only
  renamed after it matches; otherwise every chunk and the total size are
  verified before the rename.
- A failed whole-file check leaves no final file and resets the cursor.
- A wrong peer cannot create `.part`.
- The file transfer is validated with `t.validate()` and each chunk is checked
  against the file bounds.

### What file transfer does not guarantee

- Per-chunk signatures or non-repudiation for individual chunks. A malicious
  sender can sign any chunk; a signed whole-file SHA-256 is the binding
  commitment when the descriptor carries one.
- A single end-to-end content commitment when the descriptor omits the
  whole-file SHA-256: integrity then rests on the per-chunk SHA-256, the total
  size and the authenticated stream.
- Application-level protection of control frames if libp2p is broken.
  ACK/RESUME/ERROR/COMPLETE rely on the authenticated stream. If the transport
  is untrusted, every frame in both directions must be signed and bound to a
  session, not just chunks.
- Protection from a malicious saved contact: the peer can send a different
  file, send a validly signed malicious file, refuse, or send garbage. The
  receiver can only prove that the bytes match the signed descriptor.
- File content safety: there is no antivirus or content inspection.
- Path safety: the transfer package does not sanitize `Transfer.Path`; the
  integration must build it from a generated ID and reject traversal.
- Disk space or size quotas: the integration must check free space and a
  maximum file size.
- Confidentiality at rest: received files are stored as plain files.
- Protection after the final rename: the final SHA is computed from received
  bytes; later disk corruption is not detected.
- Availability: a peer can stall or abort. Per-frame deadlines exist, but there
  is no total transfer budget, and the sender can spend the whole window waiting
  for an ACK.

## Resource limits and DoS

Mitigations already in place:

- libp2p resource and connection managers bound transport memory and streams
  (`node/init.go`);
- message reads use an idle read deadline of 30 seconds (`protocol.ReadTimeout`);
- file frames are capped at 8 MiB and 5 minutes per read/write
  (`transfer/frame.go`);
- the dispatcher buffer is bounded and drops messages when full
  (`core/dispatcher.go`).

Gaps:

- an incoming `GhostMessage` body has no configured cap beyond the 32-bit length
  prefix; `protocol.ReadIncoming` buffers the declared body in memory. A peer
  can stream up to about 4 GiB and hold the stream with periodic bytes (TODO in
  `protocol/io.go`);
- there is no total transfer progress budget for either messages or files;
- there is no per-peer application quota or concurrent-transfer limit yet.

## File transfer integration checklist

- [x] Chunk SHA-256 is verified before the chunk is written.
- [x] `file_id` and offset are checked against the file transfer.
- [x] The whole-file SHA-256 is verified before the file is renamed when the
  descriptor carries one; otherwise every chunk and the total size are verified.
- [x] A whole-file hash mismatch removes `.part` and resets the cursor.
- [x] The transfer stream must come from `Transfer.Peer`.
- [x] `FILE` is not allowed from an unknown peer.
- [x] Tests reject a tampered chunk, a substituted file, and a wrong peer.
- [ ] Store a FILE message only from a verified `protocol.Incoming`. Never parse
      `GhostFileTransfer` from a raw stream or from an unverified blob.
- [ ] Treat the file transfer as untrusted until `t.configure()` and
      `t.validate()` pass, even after the envelope signature is valid.
- [ ] `Repo.Find` returns only file transfers from currently saved contacts.
      Removing a contact must invalidate its pending file transfers.
- [ ] Build the local path from the file ID. A peer-supplied name is metadata;
      reject `..`, path separators and absolute paths.
- [ ] Check the announced size against a per-file maximum and free disk space
      before creating `.part`.
- [ ] Never expose `.part` or the final file to the UI or HTTP before the
      whole-file hash passes.
- [ ] Add a total transfer progress budget and a concurrent-transfer limit;
      `maxFrameSize` and `frameTimeout` alone do not stop slowloris.
- [ ] Add integration tests for a FILE message with a bad signature, an unknown
      peer, a removed contact, a missing file transfer, and a path traversal
      attempt.

## Where the guarantees live

| Area | Mechanism | Code |
| --- | --- | --- |
| Identity | Ed25519 key, libp2p crypto | `node/key.go` |
| Transport | go-libp2p v0.49.0, TLS 1.3/Noise, TCP/QUIC, yamux | `node/init.go` |
| Message signing | Ed25519 over the protobuf payload, `Envelope` | `protocol/io.go` |
| Message parsing | length-prefixed protobuf frames | `protocol/io.go`, `protocol/message.proto` |
| Sender binding | `sender_id` vs authenticated PeerID | `protocol/io.go`, `contacts/contacts.go` |
| Contact policy | `AllowedFromUnknown`, `roster.Saved` | `protocol/helpers.go`, `node/handler.go`, `messages/router.go` |
| File hashes | SHA-256 for chunks and an optional whole file | `transfer/sender.go`, `transfer/receiver.go` |
| File peer binding | `Transfer.Peer == stream.Conn().RemotePeer()` | `transfer/service.go` |
| File frame bounds | 8 MiB max frame, 5-minute deadline | `transfer/frame.go` |
| File resume | cursor key plus re-hash of `.part` | `transfer/receiver.go`, `transfer/cursor.go` |
| Storage | BadgerDB; no encryption at rest | `storage/`, `node/key.go` |

## Out of scope and residual risks

- A compromised device, database or private key: signatures do not protect a
  host that can rewrite data or sign as the peer.
- A malicious saved contact: a signature proves authorship, not intent.
- Metadata and traffic analysis: PeerIDs, addresses, sizes and timing are not
  hidden.
- Replay: signed messages have no freshness proof; duplicate IDs are suppressed
  in storage, but there is no wire-level anti-replay window.
- At-rest encryption, secure deletion and key rotation: none of these are
  provided by the core.
- The Android app, WebView, F-Droid publishing and the SDK have their own
  security review.
