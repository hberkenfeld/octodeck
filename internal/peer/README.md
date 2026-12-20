# internal/peer – station group ("Verbund")

Connects several OctoDeck instances (one computer with several windows, or
several computers) so that:

- every logged QSO is known to all instances at once (worked-before,
  contest dupes and multipliers);
- an instance that was offline gets the QSOs it missed;
- only one instance transmits per band (the one that took the band first);
- hunting does not call a station another instance is working.

## Protocol

UDP, port 52088 by default. Datagrams go to the multicast group
`239.255.80.88` (administratively scoped, TTL 1, LAN only) and by unicast to
partners entered by address (VPN, routed networks). Several instances on one
computer listen on the same port through the multicast group.

Each datagram: JSON, newline, the first 16 bytes of an HMAC-SHA256 over the
JSON in hex. Key: SHA-256 of the group name (case-insensitive) and the group
key. Datagrams of other groups, with a wrong MAC, another protocol version or
a timestamp more than 5 min off are dropped.

| Kind | Content |
|---|---|
| `hello` | every 3 s and on change: label (computer / profile), station call, operator, TX band and since when it is held, station in the running QSO, time of the last own QSO |
| `qso` | one QSO, sent twice; dropped by id if known |
| `req` | "send me your QSOs since t" (to everyone or one origin) |
| `sync` | answer to `req`, QSOs in datagrams of about 1.2 kB |

A receiver that sees a `hello` with a newer "last QSO" than it has from that
instance asks that instance for the missing QSOs (at most every 10 s).

QSOs are kept for 90 days in `peer-qsos.jsonl` in the profile folder.

## Band lock

An instance holds the band of its TX slice from the moment TX is switched on
there. If another instance holds the same band longer, TX is refused (and a
running transmission stops before the next keying). Ties are broken by the
instance id.
