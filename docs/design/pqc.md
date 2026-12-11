---
layout: default
title: Post-quantum key exchange
parent: Design
---

# Post-quantum key exchange

Every TLS and SSH endpoint in the image offers a hybrid post-quantum key exchange,
so recorded traffic can't be decrypted later by a quantum computer.

| Program | Library | Key exchange | Where it is set |
|---|---|---|---|
| nginx, OpenVPN, strongSwan, curl, wget, net-snmp, python | OpenSSL 3.5 | `X25519MLKEM768` (OpenSSL default) | nothing to set |
| dropbear | built-in | `mlkem768x25519-sha256`, `sntrup761x25519-sha512` | `config/dropbear.conf` |
| apk | OpenSSL (`apk-openssl`) | `X25519MLKEM768` | `config/tls-backend.conf` |
| uclient-fetch, uhttpd, ddns | OpenSSL (`libustream-openssl`) | `X25519MLKEM768` | `config/tls-backend.conf` |
| msmtp | OpenSSL (`msmtp-openssl`) | `X25519MLKEM768` | `config/msmtp.conf`, `patches/feeds/packages/100-msmtp-openssl.patch` |

mbedTLS 3.6 and GnuTLS (without leancrypto) have no ML-KEM, so no program should be built against them.

msmtp's OpenSSL backend is discouraged upstream and unchanged since 2020: it sends no SNI and checks the certificate name with its own code.
GnuTLS 3.8.8+ has `X25519MLKEM768` only when built `--with-leancrypto`, and the feed doesn't ship leancrypto.
When it does, rebuild GnuTLS with it and move back to the GnuTLS `msmtp` (openwrt/packages#31672).

Programs that set their own TLS groups (OpenVPN `tls-groups`, IPsec proposals) are configured at runtime, see [VPNs](#vpns).

dropbear also uses 4096-bit RSA for new host keys and offers `hmac-sha2-512`.
It has no ML-DSA host keys: post-quantum signatures need OpenSSH.

Check what a server negotiates:

```bash
openssl s_client -connect HOST:443 -tls1_3 </dev/null 2>&1 | grep 'Negotiated TLS1.3 group'
ssh -v root@HOST true 2>&1 | grep 'kex: algorithm'
```

## VPNs

New VPNs get post-quantum defaults. Existing VPNs never change: both ends must change together.

- OpenVPN: `tls_groups` `X25519MLKEM768 X25519 secp384r1`, TLS 1.3 minimum, RSA 4096 keys.
  Clients without ML-KEM fall back to `X25519`; clients without TLS 1.3 need `tls_version_min` `1.2` on the server.
- OpenVPN static key (p2p): new servers are refused.
- IPsec: `ecp384` plus optional `mlkem768` (`ke1_mlkem768-ke1_none`), then a classic `ecp384` proposal
  for peers without ML-KEM (strongSwan 5.x), which reject any proposal with `ke`, also on rekey. IKEv1 tunnels get no ML-KEM.
  `ke_required` ("enforced" in the UI) drops `ke1_none` and the classic proposal: peers without ML-KEM can't connect.
