# Playback lifecycle and regression notes

## Causes and changes

* **Track and queue loops:** the old end handler accepted events by encoded
  track alone. Repeats share that encoding, and websocket callbacks ran in
  separate goroutines, so a delayed end could affect a newer playback. Queue
  looping also mutated the queue before the remote start succeeded, and
  dropped the completed track when the queue was full. Each start now carries
  a unique Lavalink `userData.nimoPlaybackId`. Events are processed in order
  per guild, and only matching playback events can end the current track.
* **Queue advancement:** failed remote starts left the local player looking
  active without a retry. The transition now plans the queue first, commits it
  only after the remote update succeeds, reconciles lost HTTP responses, and
  retries pending ends. Natural completion, failure, and manual skip have
  separate behavior. Autoplay is considered only after the queue and applicable
  loop mode.
* **Player display:** the previous clock could reach the track duration while
  the local state remained Playing after a missed end. End-pending and idle
  states are now explicit, and a bounded remote-state probe checks tracks
  apparently stuck at the end. Position updates are gated by the current
  playback and the last command barrier.
* **Skip:** the old button and command directly skipped. Both now share a
  listener-validated vote. The requester, configured DJ roles, and members
  with Administrator or Manage Server permission skip immediately. Other listeners
  need a strict majority, and votes are deduplicated, expired after 60 seconds
  of inactivity, and recounted on voice changes. Tracks saved before requester
  IDs were recorded cannot identify the requester for instant skip.
* **Lyrics button:** the old handler could leave an asynchronous lookup
  associated with an earlier playback or repeat of the same track. It checked
  only the track key on completion, and session state could suppress a fresh
  lookup. Both entry points now share session opening and a cancellable,
  generation-checked worker. Track transitions invalidate old work, while seek
  and pause use the player clock. Authorization and provider credits remain
  in the lookup path.

## Verification boundaries

Automated tests use synthetic tracks and original lyrics fixtures, fake
Lavalink transports, and a mocked Discord HTTP transport. They do not establish
that a particular Discord server, external Lavalink node, or lyrics provider
is reachable. Live verification requires the operator's deployment and
credentials. Discord and Lavalink network behavior and actual hosting resource
usage remain deployment checks.
