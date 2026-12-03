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

mbedTLS 3.6 and GnuTLS (without leancrypto) have no ML-KEM, so no program should be built against them.
msmtp still uses GnuTLS, so alert mail has no post-quantum key exchange yet.
Programs that set their own TLS groups (OpenVPN `tls-groups`, IPsec proposals) are configured at runtime, see [VPNs](#vpns).

dropbear also uses 4096-bit RSA for new host keys and offers `hmac-sha2-512`.
It has no ML-DSA host keys: post-quantum signatures need OpenSSH.

Check what a server negotiates:

```bash
openssl s_client -connect HOST:443 -tls1_3 </dev/null 2>&1 | grep 'Negotiated TLS1.3 group'
ssh -v root@HOST true 2>&1 | grep 'kex: algorithm'
```

## VPNs

New VPNs get post-quantum defaults from the API. Existing VPNs keep their crypto:
both ends must change together, so an update never changes it and an edit changes it only when the caller asks.

| VPN | New default | Fallback for old peers | Where |
|---|---|---|---|
| OpenVPN road warrior and tunnels | `tls_groups` `X25519MLKEM768 X25519 secp384r1`, `tls_version_min` `1.3`, RSA 3072 certificates, DH 3072 | Classic group with OpenSSL without ML-KEM; lower `tls_version_min` to `1.2` for clients without TLS 1.3 | `ns.ovpnrw`, `ns.ovpntunnel`, `ns-openvpn` PKI scripts |
| OpenVPN static key (p2p) | New servers refused (deprecated in 2.7, removed in 2.8); new p2p clients default to `AES-256-CBC` | Existing p2p tunnels keep working | `ns.ovpntunnel` |
| WireGuard | Preshared key on every new peer | Peers without one keep working | `ns.wireguard` |

Notes:

- OpenVPN 2.7 on OpenSSL 3.5 already negotiates `X25519MLKEM768` without `tls-groups`.
  The setting pins the order and drops P-256 and finite-field groups from the TLS 1.3 list.
  A TLS 1.3 client that offers only P-256 fails.
- The road warrior client profile has no `tls-groups` line: OpenVPN 2.4 doesn't know the option,
  and clients pick the hybrid by themselves when their OpenSSL has it.
- New servers require TLS 1.3 (`tls_version_min` `1.3`). OpenVPN built on OpenSSL older than 1.1.1 (for example NethServer 7) has no TLS 1.3:
  set `tls_version_min` to `1.2` on the server for those clients. Tunnel clients set no floor, so they still reach old servers.
- Adding a preshared key to an existing WireGuard peer breaks its handshake until it imports the new configuration.

Check what a tunnel negotiated:

```bash
grep 'Control Channel:' /var/log/messages | tail -1     # OpenVPN, needs verb 2 or more
wg show all preshared-keys | grep -c '(none)'          # WireGuard peers without a preshared key
```
