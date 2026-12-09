---
title: "Accountless End-to-End Encrypted Sync Over Plain Markdown Files"
description: "A sync protocol for plain Markdown folders with no email account: blind path hashes, padded sizes, a signed device chain, and no lost offline edits."
publishedAt: 2026-12-04
author: "Aleksei Leontev"
tags:
  - sync
  - cryptography
  - privacy
  - local-first
draft: false
---

Keeping a knowledge base as a folder of plain `.md` files on disk solves the long-term portability problem. You can search it with `rg`, back it up with `restic`, or open any note twenty years from now in a plain text editor. The trouble starts the moment you want that same folder on a second laptop or a phone without handing your notes to a third-party server.

Every mainstream sync option forces a specific compromise:

| Approach | Plain `.md` | E2EE | No account | Trade-off |
| --- | --- | --- | --- | --- |
| Obsidian Sync | Yes | Yes | No | Closed-source client; Standard tier caps vaults at 1 GB total and 5 MB per file |
| iCloud Drive | Yes | Optional (ADP) | No | Offloaded notes can open as empty files; brittle on Windows |
| Syncthing | Yes | Device to device (TLS); optional encrypted untrusted devices | Yes | No official iOS app, `.sync-conflict` duplicates, devices must be online at the same time |
| Remotely Save | Yes | Optional (client-side password) | No (your own cloud storage account) | Obsidian plugin; you set up and pay for the storage yourself |
| Standard Notes / Anytype / Joplin | No | Yes | Varies | Notes live inside app databases or UUID-named blobs rather than human-readable folders |

Each of these reflects a concrete trade-off. Obsidian Sync trades open-source auditability for a managed service, and its entry tier caps individual files at 5 MB, which rules out scanned PDFs and reference books. iCloud integrates tightly with Apple filesystems until macOS or iOS evicts a file and an editor reads back an empty stub. Syncthing avoids central servers, but without an always-on peer it leaves conflict files behind when a phone reconnects after days offline. Remotely Save can encrypt on the client, but it needs a cloud storage account that you set up and pay for yourself. Standard Notes, Anytype, and Joplin protect note content well, yet they give up ordinary folders and readable filenames.

We wanted a sync protocol that keeps plain `.md` files untouched on disk, requires no account, hides file paths and exact sizes from the relay, handles device theft safely, and never silently overwrites offline edits.

## Threat model and protocol design

The core assumption is that the sync relay is untrusted. It should be able to store blobs, enforce storage quotas, and reject unauthorized writes, while learning as little as possible about who you are, what your folders are called, how long your notes are, or which two notes were edited together.

### Accountless identity and recovery

There is no email signup and no password reset flow. On first setup, the client generates 12 recovery words from the BIP39 wordlist locally. Those words never leave the device; they derive the root recovery keypair. The account keys are random and stored wrapped to that recovery key, so the words can unwrap them on a new device.

If you lose the recovery words and every device, the data cannot be recovered, by you or by anyone else.

To avoid a single point of failure, the protocol also supports splitting recovery material into a 2-of-3 Shamir recovery kit using SLIP-0039. You can store one share in a password manager, one on paper, and one with a trusted person. Any two shares reconstruct the recovery key; a single share reveals nothing.

### Key wrapping and blind metadata

Each device generates its own Ed25519 signing key and X25519 key-agreement key. Adding a second device uses a QR code and a 6-digit Short Authentication String (SAS) verified out of band so the relay cannot substitute a public key during onboarding. Once verified, the existing device wraps the account keys for the new device using HPKE (RFC 9180: X25519, HKDF-SHA256, and ChaCha20-Poly1305).

Encrypting note bodies alone is not enough if the server still sees paths like `medical/2026-bloodwork.md` or watches a 412-byte note grow to 428 bytes every evening. Two mechanisms close those leaks:

1. **Blind path hashing.** Before a path touches the wire, the client normalizes it to Unicode NFC, case-folds it so macOS and Windows filesystems agree on collisions, and hashes it with HMAC-SHA256 under a key derived from the vault key. The server sees only a 32-byte digest.
2. **Compression, power-of-2 padding, and chunked AEAD.** Text notes are compressed with zstd. Every blob, text or binary, is then padded to a power-of-2 size ladder (4 KiB floor up to 1 MiB, then 1 MiB steps above that) before encryption in 1 MiB chunks with XChaCha20-Poly1305. A 300-byte stub and a 3,200-byte essay produce identically sized ciphertext on the server. Binary attachments like PDFs skip zstd but are padded the same way.

<figure>
<svg viewBox="0 0 680 250" role="img" aria-label="Architecture diagram of accountless end-to-end encrypted sync. Client Device A derives keys from 12 BIP39 words, wraps keys via HPKE, compresses and pads notes to power-of-2 buckets, encrypts with XChaCha20-Poly1305, and hashes paths with HMAC. The untrusted relay server stores opaque blobs, padded sizes, blind path hashes, and the signed device chain. Client Device B pairs via QR and 6-digit SAS, verifies the device chain, decrypts blobs, runs a 3-hash conflict check, and writes plain Markdown files to disk.">
<defs>
<marker id="sync-arrow" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse">
<path d="M 0 1.5 L 8.5 5 L 0 8.5 z" fill="var(--rust)" />
</marker>
</defs>
<text x="115" y="18" text-anchor="middle" font-size="10.5" font-weight="700" font-family="var(--font-mono)" fill="var(--ink)">TRUSTED CLIENT A</text>
<text x="340" y="18" text-anchor="middle" font-size="10.5" font-weight="700" font-family="var(--font-mono)" fill="var(--muted)">UNTRUSTED RELAY</text>
<text x="565" y="18" text-anchor="middle" font-size="10.5" font-weight="700" font-family="var(--font-mono)" fill="var(--ink)">TRUSTED CLIENT B</text>
<rect x="10" y="28" width="210" height="210" rx="6" fill="var(--paper)" stroke="var(--border-strong)" stroke-width="1.25" />
<rect x="22" y="42" width="186" height="36" rx="4" fill="var(--chip)" stroke="var(--border)" stroke-width="1" />
<text x="115" y="57" text-anchor="middle" font-size="11" font-weight="700" fill="var(--ink)">12-Word BIP39 Root</text>
<text x="115" y="71" text-anchor="middle" font-size="9.5" font-family="var(--font-mono)" fill="var(--muted)">never leaves device</text>
<rect x="22" y="88" width="186" height="36" rx="4" fill="var(--chip)" stroke="var(--border)" stroke-width="1" />
<text x="115" y="103" text-anchor="middle" font-size="11" font-weight="700" fill="var(--ink)">HPKE Key Wrapping</text>
<text x="115" y="117" text-anchor="middle" font-size="9.5" font-family="var(--font-mono)" fill="var(--muted)">X25519 + HKDF + ChaCha20</text>
<rect x="22" y="134" width="186" height="36" rx="4" fill="var(--chip)" stroke="var(--border)" stroke-width="1" />
<text x="115" y="149" text-anchor="middle" font-size="11" font-weight="700" fill="var(--ink)">zstd + Power-of-2 Pad</text>
<text x="115" y="163" text-anchor="middle" font-size="9.5" font-family="var(--font-mono)" fill="var(--muted)">4 KiB floor to 1 MiB steps</text>
<rect x="22" y="180" width="186" height="44" rx="4" fill="var(--rust)" />
<text x="115" y="198" text-anchor="middle" font-size="11" font-weight="700" fill="var(--paper)">XChaCha20-Poly1305</text>
<text x="115" y="213" text-anchor="middle" font-size="9.5" font-family="var(--font-mono)" fill="var(--paper)">1 MiB chunks + HMAC path</text>
<rect x="254" y="46" width="172" height="174" rx="6" fill="var(--chip)" stroke="var(--border-strong)" stroke-width="1.25" stroke-dasharray="4 3" />
<text x="340" y="68" text-anchor="middle" font-size="11" font-weight="700" fill="var(--ink)">Untrusted Store</text>
<line x1="270" y1="78" x2="410" y2="78" stroke="var(--border)" stroke-width="1" />
<text x="270" y="99" font-size="10.5" fill="var(--muted)">Opaque ciphertext blobs</text>
<text x="270" y="121" font-size="10.5" fill="var(--muted)">Padded bucket sizes only</text>
<text x="270" y="143" font-size="10.5" fill="var(--muted)">Blind HMAC path digests</text>
<text x="270" y="165" font-size="10.5" fill="var(--muted)">Ed25519 device chain</text>
<text x="270" y="183" font-size="9.5" font-family="var(--font-mono)" fill="var(--rust)">192 KiB cap (32 KiB</text>
<text x="270" y="196" font-size="9.5" font-family="var(--font-mono)" fill="var(--rust)">recovery reserve)</text>
<rect x="460" y="28" width="210" height="210" rx="6" fill="var(--paper)" stroke="var(--border-strong)" stroke-width="1.25" />
<rect x="472" y="42" width="186" height="36" rx="4" fill="var(--chip)" stroke="var(--border)" stroke-width="1" />
<text x="565" y="57" text-anchor="middle" font-size="11" font-weight="700" fill="var(--ink)">QR + 6-Digit SAS Link</text>
<text x="565" y="71" text-anchor="middle" font-size="9.5" font-family="var(--font-mono)" fill="var(--muted)">HPKE account key unwrap</text>
<rect x="472" y="88" width="186" height="36" rx="4" fill="var(--chip)" stroke="var(--border)" stroke-width="1" />
<text x="565" y="103" text-anchor="middle" font-size="11" font-weight="700" fill="var(--ink)">Verify Device Chain</text>
<text x="565" y="117" text-anchor="middle" font-size="9.5" font-family="var(--font-mono)" fill="var(--muted)">Ed25519 signature check</text>
<rect x="472" y="134" width="186" height="36" rx="4" fill="var(--chip)" stroke="var(--border)" stroke-width="1" />
<text x="565" y="149" text-anchor="middle" font-size="11" font-weight="700" fill="var(--ink)">Decrypt + 3-Hash Check</text>
<text x="565" y="163" text-anchor="middle" font-size="9.5" font-family="var(--font-mono)" fill="var(--muted)">fast-forward or conflict copy</text>
<rect x="472" y="180" width="186" height="44" rx="4" fill="var(--chip)" stroke="var(--rust)" stroke-width="1.5" />
<text x="565" y="198" text-anchor="middle" font-size="11" font-weight="700" fill="var(--ink)">Plain .md Files on Disk</text>
<text x="565" y="213" text-anchor="middle" font-size="9.5" font-family="var(--font-mono)" fill="var(--muted)">ordinary readable folder</text>
<line x1="220" y1="133" x2="250" y2="133" stroke="var(--rust)" stroke-width="2" marker-end="url(#sync-arrow)" />
<line x1="426" y1="133" x2="456" y2="133" stroke="var(--rust)" stroke-width="2" marker-end="url(#sync-arrow)" />
</svg>
<figcaption>End-to-end sync data flow. All key derivation, path hashing, padding, and chunk encryption happen on the client; the relay handles opaque blobs and signed device roster entries, plus the account metadata listed below.</figcaption>
</figure>

### Signed device chain and safe revocation

Without a central identity provider, devices need a verifiable way to agree on which public keys are currently allowed to read and write the vault. The protocol maintains an append-only device roster signed with Ed25519, starting from a genesis entry signed by the recovery key. Every client verifies the full chain from genesis before trusting a peer's public key or accepting a new write.

One attack against capped append-only logs is quota exhaustion: a stolen laptop could spam add-device or metadata entries until the chain hits its limit, blocking the owner from appending a revocation. The chain has a 192 KiB cap, with **32 KiB permanently reserved for entries signed by the recovery key**. Normal device operations stop at 160 KiB, so a compromised device can never fill the recovery reserve.

Revocation also has to deal with timing and in-flight writes:

- **Key rotation and log boundaries.** Revoking a device rotates the account keys and pins the exact log head boundaries as of the revocation entry. Clients reject any write signed by the revoked device after that boundary. A revoked device keeps whatever it had already downloaded.
- **72-hour notice.** A revocation signed by a device rather than by the recovery key takes effect immediately. Every other device then shows a notice about it for 72 hours, and if you did not make that revocation, the recovery words can undo it. The 72 hours do not delay the revocation.

### Non-destructive offline conflicts

Instead of last-write-wins, the sync engine uses optimistic concurrency based on a three-way hash comparison for every file: the current local file on disk, the base version last synced with the server, and the current remote head.

If local matches base and remote moved ahead, the client fast-forwards cleanly. If remote matches base and local changed, the client uploads the new revision. Only when both local and remote diverged from base does a conflict occur. In that case, the remote head is written to the canonical path and the local offline version is preserved beside it in a conflict copy. A retry of the same conflict on the same day, with identical local bytes, reuses that copy instead of making another; a different offline edit gets a copy of its own. Neither side's text is dropped.

### What the relay still sees

Padding and blind paths narrow the leak; they do not remove it. The relay still learns:

- how many items a vault holds and their padded sizes;
- when items change, so an active vault looks different from an idle one;
- the public key of your identity, the dates it was created and last used, the signed device roster, and the names you give your devices;
- the state of your subscription (plan, storage limit, dates, and the reference numbers the payment provider assigns to the subscription, the checkout, and the customer); the payment provider holds the buyer's name and email address, and those references link the two;
- counts of bytes and requests per identity, under a pseudonym, in server logs kept for 30 days;
- the network address of each connecting device, which the hosting and storage providers receive; the service does not write it into its database or logs.

The service does not read or store file contents, file names, paths, your name, your email address, or card details. The full list is in the [Numen Sync privacy policy](/sync/privacy).

## What the encryption actually costs

A common objection to client-side compression, power-of-2 padding, chunked AEAD, and Ed25519 chain verification is that it will make syncing feel sluggish on a laptop. We benchmarked the exact encryption, compression, key-wrapping, and chain-verification primitives in Go 1.26 on 2026-12-09 on two machines: a Linux laptop with an AMD Ryzen 7 6800U (8 cores / 16 threads, NixOS) and a fanless MacBook Air with an Apple M4 (10 cores, macOS 26.6.2). Throughput is payload bytes per second, as Go reports it (1 MB/s = 10^6 bytes per second); payload sizes are in MiB.

| Operation | Ryzen 7 (Linux) | Apple M4 (macOS) |
| --- | ---: | ---: |
| Text + zstd + XChaCha20-Poly1305 Seal, 1 MiB | 471 MB/s (2.2 ms) | 2,020 MB/s (0.52 ms) |
| Text + zstd + XChaCha20-Poly1305 Open, 1 MiB | 3,406 MB/s (0.31 ms) | 5,805 MB/s (0.18 ms) |
| Text + zstd + XChaCha20-Poly1305 Seal, 10 MiB | n/a | 6,060 MB/s (1.7 ms) |
| Text + zstd + XChaCha20-Poly1305 Open, 10 MiB | n/a | 8,098 MB/s (1.3 ms) |
| Binary (raw XChaCha20-Poly1305) Seal, 1 MiB | 496 MB/s (2.1 ms) | 502 MB/s (2.1 ms) |
| Binary (raw XChaCha20-Poly1305) Open, 1 MiB | 1,107 MB/s (0.95 ms) | 588 MB/s (1.8 ms) |
| Binary (raw XChaCha20-Poly1305) Seal / Open, 10 MiB | n/a | 892 / 891 MB/s (11.8 ms) |

On 1 MiB payloads, the slowest path on either machine runs at 471 MB/s, at least 3.7 times what a saturated 1 Gbps link (125 MB/s) can carry. Text runs fastest because zstd shrinks the input before the cipher touches it. The text input was synthetic Markdown prose that compresses well; real notes compress less, so expect lower text figures on them.

A binary payload of exactly 1 MiB, plus its 8-byte length prefix, is padded to 2 MiB, so the cipher processes twice the payload size. At 10 MiB the padding adds one more MiB, which is why binary throughput on the M4 rises from about 500 to 600 MB/s at 1 MiB to about 890 MB/s at 10 MiB.

<figure>
<svg viewBox="0 0 680 215" role="img" aria-label="Horizontal bar chart comparing 1 MiB payload encryption and decryption throughput in MB/s on Apple M4 and Ryzen 7 6800U. Text plus zstd Open reaches 5,805 MB/s on Apple M4 and 3,406 MB/s on Ryzen 7. Text plus zstd Seal reaches 2,020 MB/s on Apple M4 and 471 MB/s on Ryzen 7. Raw binary Open reaches 1,107 MB/s on Ryzen 7 and raw binary Seal reaches 502 MB/s on Apple M4. The slowest path is above the 125 MB/s of a 1 Gbps network link.">
<text x="4" y="20" font-size="12.5" font-weight="700" fill="var(--ink)">1 MiB blob throughput (MB/s, higher is faster)</text>
<text x="672" y="20" text-anchor="end" font-size="10.5" font-weight="700" font-family="var(--font-mono)" fill="var(--muted)">MB/s</text>
<line x1="210" y1="36" x2="210" y2="184" stroke="var(--border)" stroke-width="1" />
<line x1="330" y1="36" x2="330" y2="184" stroke="var(--border)" stroke-width="1" stroke-dasharray="2 3" />
<line x1="450" y1="36" x2="450" y2="184" stroke="var(--border)" stroke-width="1" stroke-dasharray="2 3" />
<line x1="570" y1="36" x2="570" y2="184" stroke="var(--border)" stroke-width="1" stroke-dasharray="2 3" />
<text x="200" y="54" text-anchor="end" font-size="11" font-weight="600" fill="var(--ink)">Text + zstd Open (M4)</text>
<rect x="210" y="42" width="348" height="16" rx="3" fill="var(--rust)" />
<text x="672" y="54" text-anchor="end" font-size="11" font-weight="700" font-family="var(--font-mono)" fill="var(--rust)">5,805</text>
<text x="200" y="78" text-anchor="end" font-size="11" font-weight="600" fill="var(--ink)">Text + zstd Open (Ryzen 7)</text>
<rect x="210" y="66" width="204" height="16" rx="3" fill="var(--rust)" />
<text x="672" y="78" text-anchor="end" font-size="11" font-weight="700" font-family="var(--font-mono)" fill="var(--rust)">3,406</text>
<text x="200" y="102" text-anchor="end" font-size="11" font-weight="600" fill="var(--ink)">Text + zstd Seal (M4)</text>
<rect x="210" y="90" width="121" height="16" rx="3" fill="var(--rust)" />
<text x="672" y="102" text-anchor="end" font-size="11" font-weight="700" font-family="var(--font-mono)" fill="var(--rust)">2,020</text>
<text x="200" y="126" text-anchor="end" font-size="11" fill="var(--muted)">Binary raw Open (Ryzen 7)</text>
<rect x="210" y="114" width="66" height="16" rx="3" fill="var(--border-strong)" />
<text x="672" y="126" text-anchor="end" font-size="11" font-family="var(--font-mono)" fill="var(--muted)">1,107</text>
<text x="200" y="150" text-anchor="end" font-size="11" fill="var(--muted)">Binary raw Seal (M4)</text>
<rect x="210" y="138" width="30" height="16" rx="3" fill="var(--border-strong)" />
<text x="672" y="150" text-anchor="end" font-size="11" font-family="var(--font-mono)" fill="var(--muted)">502</text>
<text x="200" y="174" text-anchor="end" font-size="11" fill="var(--muted)">Text + zstd Seal (Ryzen 7)</text>
<rect x="210" y="162" width="28" height="16" rx="3" fill="var(--border-strong)" />
<text x="672" y="174" text-anchor="end" font-size="11" font-family="var(--font-mono)" fill="var(--muted)">471</text>
<line x1="210" y1="184" x2="570" y2="184" stroke="var(--border)" stroke-width="1" />
<text x="210" y="201" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">0</text>
<text x="330" y="201" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">2,000</text>
<text x="450" y="201" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">4,000</text>
<text x="570" y="201" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">6,000</text>
</svg>
<figcaption>In-memory throughput for 1 MiB payloads in Go 1.26 on Apple M4 and AMD Ryzen 7 6800U, measured 2026-12-09. Text rows use synthetic, highly compressible Markdown.</figcaption>
</figure>

The identity operations are small too. Verifying a 32-device signed chain (33 Ed25519 entries from genesis) takes 4.3 ms on the Ryzen 7 6800U; a 10-device chain takes 1.6 ms, and a single-device chain takes 0.26 ms. On the Apple M4, wrapping account keys for a new device with HPKE takes 72 microseconds and unwrapping takes 95 microseconds. We measured chain verification only on the Ryzen 7 and key wrapping only on the M4.

## What the benchmarks leave out

These are CPU-only microbenchmarks on in-memory buffers. They do not measure TLS handshakes, HTTP round-trips, object-store write amplification, or OS file-watcher jitter when a script edits hundreds of files at once. They also do not measure mobile battery draw or iOS and Android background sync limits.

Small-note padding and per-call compression setup carry real costs. Padding every text note to a 4 KiB floor means 5,000 tiny 200-byte stub notes occupy roughly 20 MB of padded ciphertext on the wire and in remote storage instead of 1 MB. On Linux, sealing a 4 KB note took 0.46 ms (about 9 MB/s) because initializing a fresh zstd encoder allocates a fixed buffer per call. For interactive saves that half-millisecond is invisible; for a cold upload of thousands of tiny notes, reusing encoder instances matters.

## When to use Syncthing, Git, or Obsidian Sync instead

Choose **Syncthing** or **Git** if you want zero recurring sync fees and already run your own home server, VPS, or always-on desktop peer. Git gives you full commit history, diffs, and branch merges that a file sync protocol does not try to replicate. Syncthing keeps traffic entirely off third-party relays when your devices share a local network.

Choose **Obsidian Sync** if you already live inside Obsidian's plugin ecosystem and need mature mobile sync today, and your vault fits comfortably inside its storage and per-file limits.

## How this fits into Numen

We built this protocol for [Numen](/), a free and open-source (AGPL-3.0) desktop workspace for plain Markdown notes, books, and PDFs. Because Numen stores everything in ordinary folders on disk, you never have to use our sync service. You can point Git, Syncthing, or any folder sync tool at your vault directory and keep working offline.

If you want managed, accountless end-to-end encrypted sync using the exact protocol described above, [Numen Sync](/sync) is our optional paid relay. It has no 5 MB per-file limit, so PDFs and large audio files sync too. Desktop sync is ready today; mobile sync is still in active development.
