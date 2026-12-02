# Changelog

## [0.2.1](https://github.com/na06081997-star/CRM_Project/compare/v0.2.0...v0.2.1) (2026-12-02)


### Bug Fixes

* liens directs vers la demande + annulation d'une occurrence ou de la série ([#9](https://github.com/na06081997-star/CRM_Project/issues/9)) ([74fdbdc](https://github.com/na06081997-star/CRM_Project/commit/74fdbdc3e0726246d21859227be1f63dffc3e0de))

## [0.2.0](https://github.com/na06081997-star/CRM_Project/compare/v0.1.0...v0.2.0) (2026-12-02)


### ⚠ BREAKING CHANGES

* coordinators no longer access the admin interface.

### Features

* **auth:** optional access code for the demo login ([f5db512](https://github.com/na06081997-star/CRM_Project/commit/f5db512b7a4cdd64a489cf84108555084204a5fd))
* **auth:** password + e-mail code login, invitations and Hostinger SMTP ([5fd1e80](https://github.com/na06081997-star/CRM_Project/commit/5fd1e801321196d17c73d97b8d42621b858400c2))
* **branding:** client organization identity alongside the product brand ([79e0f07](https://github.com/na06081997-star/CRM_Project/commit/79e0f07877949ccabe10da1fe9c6d7a093fd0241))
* **contracts:** sign digital contracts in a self-hosted OpenSign ([0ef0b63](https://github.com/na06081997-star/CRM_Project/commit/0ef0b636223023788a55e479da7790513102ef1b))
* **coordinators:** show how the signing link was delivered and share it on WhatsApp ([633780b](https://github.com/na06081997-star/CRM_Project/commit/633780b5d286a17650f4fd4247a3a8ea391ce555))
* **demo:** real Maale Ramot people and rooms, "מנהל תפעול" role label, bigger signage announcements ([05d1ac8](https://github.com/na06081997-star/CRM_Project/commit/05d1ac860976261a629b832432a9422995c0d146))
* **deploy:** harden step — auto-reboot updates, sysctl, nightly DB backups, Docker cleanup ([e229e20](https://github.com/na06081997-star/CRM_Project/commit/e229e203a8a70f5af22d8e1f43964224a2f3ef34))
* **deploy:** VPS bootstrap and Dokploy-ready multi-client compose ([e8d7a53](https://github.com/na06081997-star/CRM_Project/commit/e8d7a53423eab4c28110c1d2def7d196395a5cbc))
* **export:** Excel exports of the calendar and payments ([b8dd80e](https://github.com/na06081997-star/CRM_Project/commit/b8dd80e346436a6d186dd7a93fa24246db11b252))
* **export:** standard-library .xlsx writer for Hebrew RTL exports ([#1](https://github.com/na06081997-star/CRM_Project/issues/1)) ([63a2436](https://github.com/na06081997-star/CRM_Project/commit/63a2436edd6582279adf8523866321f1cbda2608))
* hardening, MCP server, audit journal, configurable notifications, branded e-mails ([#3](https://github.com/na06081997-star/CRM_Project/issues/3)) ([e031b10](https://github.com/na06081997-star/CRM_Project/commit/e031b10916a614642d0d4454384b338753cf3f00))
* **labels:** admin role shown as "מנהל/ת מינהל" ([34c38ca](https://github.com/na06081997-star/CRM_Project/commit/34c38caa8c6ee399ac6c3cf50e5875b844fec2e9))
* **mobile:** phone-first layout for managers and coordinators ([6293e35](https://github.com/na06081997-star/CRM_Project/commit/6293e35d5e92edbaaab0e05af5c447a1f512ec17))
* **notify:** e-mail is the only notification channel ([8babb2f](https://github.com/na06081997-star/CRM_Project/commit/8babb2f2a564ac1a25be8366fc43446c268f2736))
* photo / attachment buttons everywhere, manager task photos, customer contracts ([fefc8e9](https://github.com/na06081997-star/CRM_Project/commit/fefc8e9b8884a840180c8dc9f6d1bb8422afb38f))
* **portal:** CRM workspace for coordinators following the portal mockup ([719f876](https://github.com/na06081997-star/CRM_Project/commit/719f8767584941e6fca888b5cf7a3b3fb031dcf4))
* QA round — tickets, weekly activities, coordinator contracts, payment filters ([6ec7998](https://github.com/na06081997-star/CRM_Project/commit/6ec799887c58729225d03fac66bc203bf98761d8))
* release flow — version in /api/health, skills, breaking-change check ([#4](https://github.com/na06081997-star/CRM_Project/issues/4)) ([f0b4fba](https://github.com/na06081997-star/CRM_Project/commit/f0b4fbadf481c1e7ec6a9aa9ca691df3b38edf4b))
* super admin / manager / coordinator roles with coordinator area ([7332e36](https://github.com/na06081997-star/CRM_Project/commit/7332e364f3d458d5a7463acbace7e3cfabe537a5))


### Bug Fixes

* **api:** survive flaky connections instead of "Failed to fetch" ([725c75a](https://github.com/na06081997-star/CRM_Project/commit/725c75a0cf50d6edb7571c7113c288410a740e63))
* **backend:** report the release version instead of "dev" ([b2e06c4](https://github.com/na06081997-star/CRM_Project/commit/b2e06c42aea7b0d3b0946db94ab5215bfe45340c))
* **ci:** release-please opens its release PR on main ([#6](https://github.com/na06081997-star/CRM_Project/issues/6)) ([6afdd84](https://github.com/na06081997-star/CRM_Project/commit/6afdd84f5285b96d852addf863b2937cc865d65d))
* **contracts:** the send answer shows the OpenSign contract ([2920ce5](https://github.com/na06081997-star/CRM_Project/commit/2920ce53f477aea5080fd3cf32d35cee492e3307))
* **docker:** use Traefik v3.6 for Docker Engine 29 API and drop BuildKit syntax pull ([dd41913](https://github.com/na06081997-star/CRM_Project/commit/dd41913a3f77c20e07828687b11a0b9da5be98e1))
* **opensign:** claim the OpenSign account at start-up ([8b6ab75](https://github.com/na06081997-star/CRM_Project/commit/8b6ab75395c25851acfcb8c9d99488a67a0c33f0))
* **rooms:** empty instance no longer spins forever; TDD tooling ([a842c78](https://github.com/na06081997-star/CRM_Project/commit/a842c7855a4b142318abcf4e0706e1db57782a54))
