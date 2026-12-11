# Inventory capture completion research

The scanner's required-data check can pass while inventory records are still
arriving. The observations below concern individual message validation and
potential criteria for ending a guided scan.

## Capture comparison

Three private captures were replayed with the scanner's packet selection and
deduplication. Channel 3 was examined in both directions on the selected game
connection. Its opening resolved to `BP_PlayerControllerBase_C` in capture B.
The other two channel openings were not resolved, but their channel 3 messages
used the same inventory framing. Channel 4 resolved to
`BP_PlayerStateBase_C` in all three captures.

Times are seconds from the first source packet. A structured inventory message
is a reconstructed actor message with two lengths that reach its end and an
observed eight-bit field of `0x85`. The last new raw resource is measured
separately because the scanner also decodes records directly from datagrams.

| Capture | Recorded span | Last structured inventory message | Last new raw resource | Last reconstructed server message on channel 3 |
| --- | ---: | ---: | ---: | ---: |
| A | 45.007 | 20.052 | 20.201 | 20.052 |
| B | 34.989 | 17.054 | 17.050 | 34.138 |
| C | 30.010 | 21.194 | 21.394 | 21.194 |

This framing matched 648 of the 652 channel 3 messages that carried the same
105-bit suffix. The field value `0x85` has no verified RPC or property name.
The suffix occurs on equipment and other account messages as well as resource
messages. A separate structural walk validated 29 individual resource lists
using their declared entry count and a consistent 105-bit remainder. No
transfer-wide count was identified.

## Messages near the inventory boundary

- Captures A and B have 91-bit server messages near the boundary and earlier
  messages of the same size. Their near-boundary payloads differ. Neither
  bit pattern appeared in the selected inbound datagrams of capture C.
- Client messages with the observed field `0x57` span both sides of the
  boundary. They first appeared at 13.394, 12.808 and 14.722 seconds
  respectively, several seconds before the last resource records. Their
  near-boundary spacing was approximately half a second.
- Capture C had six client messages with the observed field `0xBB` shortly
  after the last resource arrivals. The field was absent from the decoded
  channel 3 client messages of captures A and B.
- In the three seconds following the last-new-resource boundary, no exact
  channel 3 payload or structural shape was shared across all three captures.
  The only common field value in length-validated messages in that window
  was the recurring client field `0x57`.

No end-of-inventory signal was confirmed. Raw records in captures A and C
arrived after the last server message reconstructed on channel 3.

## Messages before the first inventory lot

Each replay contained one client datagram with two channel 4 messages of 350
and 1,649 bits shortly before the first structured inventory message. Channel
4 was identified as `BP_PlayerStateBase_C`. The 350-bit message was identical
across the captures. The 1,649-bit message had 1,637 invariant bits and the
same three content blocks in all three captures. The pair occurred once per
capture. Its message names and role in requesting or acknowledging data remain
unverified.

| Capture | Client message pair | First structured inventory message | Last new raw resource |
| --- | ---: | ---: | ---: |
| A | 11.456 | 11.539 | 20.201 |
| B | 10.940 | 11.072 | 17.050 |
| C | 12.780 | 13.181 | 21.394 |

The pair preceded the first structured message by 0.083 to 0.401 seconds.
It is a candidate reference point for the start of the inventory transfer.

The upstream search compared fixed-width and Unreal packed integers on
channels 0, 3 and 4 before the first inventory message and between that
message and the first raw resource. It searched the first and last 2,048
bits of longer messages. No common field location matched the observed
equipment, Arc or resource totals, or the number of structured inventory
messages, across all three captures. Matches for smaller counts appeared at
multiple unrelated positions and did not establish a total. A separate
fixed-width comparison within the client message pair also found no common
location matching any of the tested totals, including the number of distinct
inventory payloads. Capture C had 443 structured inventory observations for
135 distinct payloads, so observation counts are unsuitable as expected
server totals.

## Timing experiments

At 30 seconds, all three replays matched their full captures for characters,
Arcs, equipment and placements, resources, furniture and the Puka rank. On
the recorded traffic, two seconds of inactivity yielded matching results at
22.201, 19.054 and 23.795 seconds respectively. The simulation used the
connection selected from the full capture. It counted decoded server bunches
and new or changed raw resource records as activity.

In a separate replay, a synthetic three-second pause inserted before the
final arrivals caused that rule to pass with no pending Unreal fragments and
only 144 of 161 resources.

## Live observation

During a guided scan with diagnostics enabled, a separate read-only Packet
Monitor stream observes IPv4 UDP traffic on network interfaces. It looks for
the client message pair above in one datagram and follows the reverse flow.
After two seconds without a recognized server bunch or a changed raw resource,
the helper decodes the available prefix. The observation records a potential
stop time when that prefix passes the required-data check.

The guided capture runs for its configured window, which defaults to 30
seconds. Afterward the helper replays the file up to the estimated stop time
and compares it with the full import. The log reports changed records by domain
and, separately, any differences between the live snapshot and the file prefix.
It reports the time spent decoding the proposed prefix and replaying it for
comparison, alongside elapsed capture times and aggregate counters. An
unavailable or overloaded live stream is recorded in the log and leaves the
normal import path available.
