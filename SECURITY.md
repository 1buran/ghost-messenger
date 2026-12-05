# Security model

Ghost Messenger is a decentralized 1:1 messenger built on libp2p. This document
describes the cryptographic building blocks, what the core guarantees, what it
does not guarantee, and the security requirements for integrating file transfer.

It covers the Go core in this repository. The Android app, its WebView, the
private F-Droid repository and the SDK are separate repositories and are not
covered here.

In one sentence: the core guarantees that messages are authentic and unmodified,
that v1 messages come from the PeerID they claim and v2 messages come from a
device authorized by the saved account key, that conversation data from unknown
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
  `crypto.GenerateEd25519Key(rand.Reader)`. The key is marshaled with
  `crypto.MarshalPrivateKey` and stored in BadgerDB under `ghost.key`. It is
  **not encrypted at rest** (see the TODO in `node/key.go`).
- That key is the device key, and the libp2p PeerID is derived from its public
  part. In the current compatibility mode the same key is also the account key;
  a linked device is expected to hold only its device key and an account-signed
  certificate.
- `AccountID` is the 11-character external ID: the first 8 bytes of BLAKE3 over
  the account PeerID string, base64url-encoded. `GhostID` is the same short ID;
  the legacy PeerID remains the device transport ID.
- `GhostDeviceCert` is an account-key signature over `{account_id, account_pub,
  device_pub, device_name, issued_at, desktop}`. The account public key is the
  trust anchor; `AccountID` is only a short UI/storage key; `desktop` is display
  metadata that selects the device icon.
- The current master issues a self-signed certificate because its account key
  and device key are the same. A linked device receives a certificate through
  pairing, signed by the account key; the account key never leaves the master.
- Pairing starts on the new device: it shows a one-time
  `ghost://pair/device` link with its PeerID, listen addresses and a 32-byte
  secret (5-minute TTL). Adding that link is the master's explicit consent; the
  remaining exchange is automatic. Every stage is one short
  `/ghost/pair/devices/1.0.0` stream carrying one frame; the sender closes it and does
  not wait for a reply. The master sends `PAIR_HELLO`; the device public key is
  derived from the authenticated transport peer. The joiner validates the hello
  and opens its own stream with `PAIR_ACK` (or `PAIR_ERROR`), the master issues
  the certificate and sends `PAIR_ACCEPT`, and the joiner opens a stream with
  `PAIR_COMPLETE` after saving it. The master acknowledges `PAIR_COMPLETE`; the
  joiner retries failed sends and keeps the completed state until that ACK,
  `PAIR_ERROR`, or the TTL expires. Completed stages are not reset when one
  stream breaks. After a failure the master
  repeats the request or the joiner generates a new link. The joining device
  must restart to run under the paired account.
- Verified device certificates are stored persistently by device PeerID
  (`device:<PeerID>`). The in-memory cache is only an optimization. A contact
  pins the account public key; the first contact is TOFU, and accepting the MEET
  is the consent step.
- There is no key rotation, recovery or revocation yet. Losing the database
  changes the identity and every contact loses the old peer. Compromise of the
  account key compromises the account; a compromised secondary device is
  bounded by its certificate, but cannot be revoked yet.

## Cryptographic flow

These diagrams use the current compatibility mode: the master's account key and
device key are the same. A second device receives a separately issued
certificate through `/ghost/pair/devices/1.0.0`: it shows a one-time
`ghost://pair/device/...` link, and the master approves it by pasting or opening
that link in Settings. The joining device restarts under the account after the
certificate is saved.

### Keys, IDs and certificates

```text
Account A
  KA_priv   account private key, master only
  KA_pub    account public key, pinned by contacts
  accA      AccountID = base64url(BLAKE3(PeerID(KA_pub))[:8])

     |
     |  Sign_KA(canonical cert body)
     |
     +--> C1 = GhostDeviceCert{ body: {accA, KA_pub, K1_pub, "Pixel 7"}, sign }
     |         device A1: K1_priv, P1 = PeerID(K1_pub)
     |
     +--> C2 = GhostDeviceCert{ body: {accA, KA_pub, K2_pub, "Laptop"}, sign }
               device A2: K2_priv, P2 = PeerID(K2_pub)

Current master: KA == K1, so C1 is self-signed.
```

### First message from a new device

```text
A2 (P2, K2, C2)                                  B (contact accA, pins KA_pub)
      |                                                    |
      | 1. /ghost/chat/1.0.1                               |
      |    Envelope { payload, sign = Sign_K2(payload) }   |
      |    payload.sender_id = accA                        |
      |--------------------------------------------------->|
      |                                                    | device:P2 not found
      |                                                    | pending[M] = envelope
      | 2. /ghost/device/1.0.0                             |
      |    CERT_REQUIRED { account_id: accA }              |
      |<---------------------------------------------------|
      |                                                    |
      | 3. DEVICE_CERT { cert: C2 }                        |
      |--------------------------------------------------->|
      |                                                    | verify C2 against pinned KA_pub
      |                                                    | store device:P2 -> C2
      |                                                    | verify pending[M] with K2_pub
      |                                                    | dispatch + ACK
```

The receiver opens the control stream back to the device that sent the message.
The old master does not have to be online.

### Established device

```text
A2 (P2, K2)                                  B
      |  Envelope { payload, sign = Sign_K2(payload) }     |
      |  no cert                                           |
      |--------------------------------------------------->|
      |                                                    | device:P2 exists
      |                                                    | sender_id == accA
      |                                                    | K2_pub.Verify(payload, sign)
      |                                                    | dispatch
```

B's state:

```text
contact: accA -> pinned KA_pub
device:  P2   -> C2 (account accA, device K2_pub)
```

### What B verifies

```text
pinned KA_pub
   |
   | 1. verify C2.sign over the canonical certificate body
   v
C2.body
   |-- account_id == sender_id (accA)
   |-- AccountID(C2.account_pub) == account_id
   |-- C2.account_pub == pinned KA_pub
   |-- DevicePeerID(C2.device_pub) == transport PeerID P2
   |
   | 2. K2_pub.Verify(payload, sign)
   v
accept into conversation accA
```

The in-memory certificate cache is only an optimization. The persistent trust
and routing record is `device:<PeerID>` in BadgerDB.

### v1 compatibility

```text
A1 (P1, K1)                                  B
   |  Envelope { payload, sign = Sign_K1(payload) }      |
   |  payload.sender_id = GhostID(P1)                    |
   |---------------------------------------------------->|
   |                                                     | GhostID(sender_id) == GhostID(P1)
   |                                                     | P1.ExtractPublicKey().Verify(payload, sign)
   |                                                     | dispatch
```

v1 has no `GhostDeviceCert`: the transport key is the identity. This path is tried
only when no device entry exists and the short sender ID matches the transport
peer. It compares the 64-bit GhostID; the full PeerID is not compared in v1.

### Who signs what

```text
signer          signature over                    verifier
--------------  --------------------------------  ------------------------------
KA_priv         canonical GhostDeviceCert body  KA_pub pinned for the account
K2_priv         exact Envelope.payload bytes      C2.device_pub from device:P2
K1_priv (v1)    exact Envelope.payload bytes      public key extracted from P1
```

### Chat frame layout

```text
/ghost/chat/1.0.1

  +----------------+--------------------------------------+
  | uint32 length  | Envelope (protobuf)                  |
  +----------------+--------------------------------------+
                   | payload: GhostMessage{sender_id,...} |
                   | sign:    Sign_K2(payload)            |
                   +--------------------------------------+
```

`sender_id` is the AccountID in v2 and the legacy GhostID in v1. New clients
request the certificate over `/ghost/device/1.0.0`; chat envelopes never carry it.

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

- The message stream is `/ghost/chat/1.0.1`; the length prefix is **not signed**.
- In v1 `sign` is an Ed25519 signature by the transport key and `sender_id` is
  the legacy GhostID. The receiver compares the short ID with the authenticated
  peer and verifies `sign` with the public key extracted from that PeerID.
- In v2 `sign` is an Ed25519 signature by the device key and `sender_id` is the
  AccountID. The certificate never travels in the chat envelope: a cert-less
  message from a device the receiver has not stored is buffered and the receiver
  requests the certificate on the separate `/ghost/device/1.0.0` stream
  (`CERT_REQUIRED` -> `DEVICE_CERT`). The receiver verifies the certificate
  against the pinned account key and the transport PeerID, stores
  `device:<PeerID>`, and drains the buffered messages. All chat envelopes carry
  only `payload` and `sign`, so their wire size matches v1.

`node.GhostMessageStreamHandler` reads the envelope without verifying it, checks
the UUID and the contact policy, then verifies the sender:

1. a stored device entry exists: check `sender_id == account_id` and verify
   `sign` with the stored device key;
2. no entry: try the legacy v1 check (transport key and short sender ID); if it
   fails, buffer the message and request the certificate.

Only verified messages reach the dispatcher. `messages.Router` repeats the
contact policy before handling the type.

`protocol.AllowedFromUnknown` allows only MEET*, SPEC and ACK from a peer that is
not a saved contact. Conversation data (TEXT, HTML, IMAGE, FORWARD, FILE, ...)
is dropped from unknown peers.

### What message signing guarantees

- v1 authenticity: the payload was signed by the key behind the authenticated
  transport PeerID, and `sender_id` is that PeerID's short GhostID.
- v2 authenticity: the payload was signed by a device key whose `GhostDeviceCert` is
  signed by the account key pinned for the contact. The sender account ID and
  the transport device PeerID are both checked.
- Integrity: a modified payload fails verification.
- Transport protection: message bytes are encrypted and authenticated by
  libp2p.
- Authorship is publicly verifiable from the signed payload and the sender's
  public key. Ed25519 signatures are non-repudiable.
- A new device is accepted without adding a second contact: the same account ID
  maps to the same conversation, and the certificate proves the device belongs
  to the account.

### What message signing does not guarantee

- Confidentiality from the recipient: the recipient sees the content.
- Application-layer end-to-end encryption independent of libp2p: the payload is
  protected by the transport in transit and is stored in plaintext.
- Freshness or anti-replay: there is no nonce and no timestamp validation. A
  recorded signed message can be replayed. Storage rejects a duplicate message
  ID, but a replay can still reach the dispatcher, ACK path and UI handlers;
  handlers are expected to be idempotent.
- v1 identity binding is only the 64-bit GhostID: the full transport PeerID is
  not compared by `VerifyV1`. v2 pins the full account public key and compares
  the full device PeerID.
- Protection from account-key compromise: its holder can issue device
  certificates and sign as the account. There is no revocation, rotation or
  recovery yet.
- Protection from a compromised secondary device: it can sign as the account
  until its certificate is revoked; revocation is not implemented yet. It
  cannot issue certificates without the account key.
- Certificate privacy: the certificate, its `device_name` and its `desktop`
  flag are public to contacts.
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
- incoming `GhostMessage` frames are capped at 8 MiB (`protocol.MaxMessageSize`)
  and allocated exactly after the length check; the `/send-image` body is capped
  at the same limit (`handlers/send.go`);
- file frames are capped at 8 MiB and 5 minutes per read/write
  (`transfer/frame.go`);
- the dispatcher buffer is bounded and drops messages when full
  (`core/dispatcher.go`).

Gaps:

- there is no total transfer progress budget for either messages or files, so a
  peer that dribbles bytes can hold a stream and its buffers up to the idle
  deadline (TODO in `protocol/io.go`);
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
| Identity | Ed25519 device key; account key + `AccountID` | `node/key.go`, `identity/account.go` |
| Device authorization | `GhostDeviceCert` signed by the account key, stored by device PeerID | `identity/cert.go`, `node/device/`, `storage/devices/` |
| Device pairing | joining-device `ghost://pair/device` link, 32-byte secret, 5-minute TTL, one-frame `PAIR_HELLO`/`PAIR_ACK`/`PAIR_ACCEPT`/`PAIR_COMPLETE`/`PAIR_ERROR` stages; `PAIR_COMPLETE` is retried until ACK or error | `protocol/pair_devices.proto`, `node/pairing/` |
| Transport | go-libp2p v0.49.0, TLS 1.3/Noise, TCP/QUIC, yamux | `node/init.go` |
| Message signing | v1 transport key, v2 device key; Ed25519 over `Envelope.payload` | `protocol/io.go` |
| Message parsing | length-prefixed protobuf frames | `protocol/io.go`, `protocol/message.proto` |
| Sender binding | v1 short GhostID vs PeerID; v2 account ID + full device PeerID | `protocol/io.go`, `identity/verify.go`, `node/handler.go` |
| Device control | `/ghost/device/1.0.0`, `CERT_REQUIRED` -> `DEVICE_CERT` | `protocol/device_control.proto`, `node/device/service.go` |
| Pending messages | bounded per-peer buffer, 1-minute TTL | `node/device/pending.go` |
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
