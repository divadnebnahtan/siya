I want to share my location with my friends, and many of them want to share theirs with me.

Why do location sharing apps all suck?
- Life360, Google Maps: Privacy nightmare if you care about surveillance pricing or car insurance premiums.
- Apple Find My: now they sing (iOS), now they sob (Android).
- Naive OwnTracks/Traccar/Dawarich/Overland/Home Assistant Companion/GPSLogger: anyone actually understand how to set these up for social use?
- Grid, WhereFam: not trusting the server is *too* private for me. I want the benefits of a trusted permanent node.

<img src="assets/venn.svg" width=500 />

# SIYA: Single(s) In Your Area
Self-hosted location sharing app for you and your friends :)

In terms of architecture: the backend is in Go exposing a Chi API; the frontend is in SvelteKit (TS). It connects to an existing Traccar server and exposes a website that acts as the viewing portal for clients, which can be added as a PWA.

Advantages
- You alone control the data
- No ads or subscriptions
- iOS and Android compatible with web app

Disadvantages
- Requires a server
- Requires both an app and a website (which can be added as a web app) to function properly. Former for sending, latter for viewing. There is only hate in my heart for app store licensing costs.

# Roadmap

## Backend

- [x] Fetch devices and latest positions from Traccar (REST).
- [x] Store latest positions in memory.
- [X] Refresh locations continuously (REST).
- [X] Refresh locations continuously (websockets).
- [ ] Setup Chi API.
- [ ] Stream live locations (REST).
- [ ] Stream live locations (websockets).
- [ ] Get history in range from Traccar.
- [ ] Expose history in range.

## Auth

- [ ] Siya accounts. 
- [ ] Sign-in.
- [ ] Harden security.
- [ ] Link accounts to devices.
- [ ] Perms mechanism e.g. circles - TBD.
- [ ] Fine-grained perms (live, history, etc).
- [ ] Temporary sharing rules.

## Frontend

- [ ] Make contact with backend.
- [ ] Map.
- [ ] Show current locations on map.
- [ ] Live update functionality (last update time, connection status, stale marker).
- [ ] Controls for sign-in, access.
- [ ] Location history.
