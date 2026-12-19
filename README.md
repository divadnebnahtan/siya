I want to share my location with my friends, and many of them want to share theirs with me.

Why do location sharing apps all suck?
- Life360, Google Maps: Privacy nightmare if you care about surveillance pricing or car insurance premiums.
- Apple Find My: now they sing (iOS), now they sob (Android).
- OwnTracks/Traccar/Dawarich/Overland/Home Assistant Companion/GPSLogger: anyone actually understand how to set these up for social use?
- Grid: Amazing project. Best alternative. Only problem is if I want to make changes, the codebase is 93.3% Dart, 4.6% Shell, 1.2% JS, 0.5% Swift, 0.2% Ruby, 0.1% C (not willing to use any of these)
- WhereFam: P2P-slop. There are benefits to having a permanent node.

<img src="assets/venn.svg" width=500 />

# SIYA: Single(s) In Your Area

Self-hosted location sharing app for you and your friends :)

## Architecture:

Backend written in Go
  - HTTP server reads the raw OsmAnd from the Traccar Client
  - No Traccar server required
  - Creates a database on an existing PostgreSQL (+PostGIS) instance
  - Serves API using Chi

Frontend is in SvelteKit (TS)
  - PWA
  - Connects to API
  - Map TBD

## Advantages and disadvantages

Advantages
- You alone control the data
- No ads or subscriptions
- iOS and Android compatible with web app

Disadvantages
- Requires a server
- Requires both an app and a website (which can be added as a web app) to function properly. Former for sending, latter for viewing. There is only hate in my heart for app store licensing costs.
- 
# Roadmap

## Backend

- [X] Open HTTP server with basic handler.
- [X] Parse request format.
- [X] Validate OsmAnd values.
- [X] Create/connect basic PostgreSQL DB.
- [ ] Setup DB OsmAnd schema.
- [ ] Read and write data to DB.
- [ ] Setup Chi API.
- [ ] Stream live locations (REST).
- [ ] Stream live locations (websockets).
- [ ] Create route for location range.
- [ ] Add advanced filters to location range.

## Auth

- [ ] Siya accounts. 
- [ ] Sign-in.
- [ ] Harden security.
- [ ] Link accounts to devices.
- [ ] Perms mechanism e.g. circles - TBD.
- [ ] Fine-grained perms (live, history, etc).
- [ ] Temporary sharing rules.

## Frontend

- [ ] Make contact with API.
- [ ] Map.
- [ ] Show current locations on map.
- [ ] Live update functionality (last update time, connection status, stale marker).
- [ ] Controls for sign-in, access.
- [ ] Location history.
