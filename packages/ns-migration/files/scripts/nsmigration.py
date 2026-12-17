#!/usr/bin/python3

#
# Copyright (C) 2022 Nethesis S.r.l.
# SPDX-License-Identifier: GPL-2.0-only
#

import re
import json
import argparse
from euci import EUci
from nethsec import objects, utils

# Global print function
vprint = print

#
# Parse command line arguments, initialize UCI and read export file
# Return a tuple of:
#  - euci pointer
#  - hash of parsed export data
#  - hash of network to be remapped, like { oldmac => newmac }
#
def init(data_file):
    global vprint

    # Parse command line arguments
    parser = argparse.ArgumentParser(description="Import network and basic firewall configuration")
    parser.add_argument("--quiet", "-q", action="store_true", help="don't print executed actions to stdout")
    parser.add_argument("--map", "-m", action="append", help="map an old network interface to a new one, syntax example with MAC addresses: 'ae:12:3b:19:0a:2a=0b:64:31:69:ae:8a'")
    parser.add_argument("export_dir", nargs=1, help="export directory with uncompressed files")
    args = parser.parse_args()

    # Define print as an empty function if 'quiet' options is enabled
    vprint = print if not args.quiet else lambda *a, **k: None

    # Initialize UCI pointer
    u = EUci()

    # Read NS7 network configurations
    try:
        f = open(f'{args.export_dir[0]}/{data_file}')
        data = json.load(f)
        f.close()
    except:
        data = dict()

    # Prepare network map
    nmap = dict()
    if args.map:
        for m in args.map:
            (old, new) = m.lower().split("=")
            nmap[old]=new

    return (u, data, nmap)

#
# Remap the given MAC address to a new one
#
# If the old MAC must be remapped, return the new MAC address.
# Otherise, return the old MAC address.
#
def remap(hwaddr, network_map):
    try:
        return network_map[hwaddr]
    except:
        return hwaddr

#
# Return the ns_description of a migrated NS7 object: '<key>' or '<key> - <description>', max 64 chars
#
def object_description(key, description):
    description = re.sub(r"[\x00-\x1f\x7f-\x9f]", " ", description or "").strip()
    if description and description.lower() != key.lower():
        return f"{key} - {description}"[:64]
    return key[:64]

#
# Return True if section objects.<oid> is the host set migrated from the NS7 object <key>
#
def object_owned(u, oid, key):
    try:
        desc = u.get("objects", oid, "ns_description", default="")
        owned = desc == key[:64] or desc.startswith(f"{key} - "[:64])
        return u.get("objects", oid, default=None) == "host" and owned
    except Exception:
        return False

#
# Return the NethSecurity reference ('objects/<id>', 'dhcp/<id>' or 'users/<id>' for 'vpn-rw-<user>') of a NS7 object '<type>;<key>', or None
#
def object_ref(u, ref):
    try:
        (otype, key) = ref.split(";", 1)
        oid = utils.get_id(key)
        types = ("host", "host-group", "cidr", "iprange")
        if otype in types and object_owned(u, oid, key):
            return f"objects/{oid}"
        dtype = u.get("dhcp", oid, default=None)
        dname = u.get("dhcp", oid, "name", default=None)
        if otype == "host" and dtype in ("host", "domain") and dname == key:
            return f"dhcp/{oid}"
        if otype == "host" and key.startswith("vpn-rw-"):
            # link only to a unique name: NS7 users of other domains lose @domain
            users = []
            for user in objects.list_vpn_users(u):
                if user["name"] == key[len("vpn-rw-"):]:
                    users.append(user)
            if len(users) == 1:
                return users[0]["id"]
    except Exception:
        pass
    return None
