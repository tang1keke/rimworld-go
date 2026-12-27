# internal/application/game/aging

## Purpose
Owns deterministic MED-08 chronic progression and onset for native pawns, including world pawns, and everyone's daily age.

## Contracts
StepIDs operates on only the passed authoritative pawn IDs; the caller selects map patients or off-map pawns. Step retains the original hourly/daily cadence and stream draws.

Day is the only writer of daily age: every colonist and prisoner, wherever they are, once each biological day of the calendar at their own hour (scaled by biological_age_rate while awake, unchanged in stasis), and the birth of animals asleep in a casket.

## Invariants
Source-compatible old-save, replay, and MED-14 chronic tests retain their deterministic results.
