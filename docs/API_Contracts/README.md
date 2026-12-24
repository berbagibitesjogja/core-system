# Berbagi Bites Jogja API Contracts

This directory contains the official API specifications, data models, role guardrails, and request/response contracts for the Berbagi Bites Jogja Core System (`/api/v1`).

## Available Contracts

| Domain | File | Description |
| :--- | :--- | :--- |
| **Authentication** | [`Auth.md`](./Auth.md) | Local staff login, refresh token rotation, logout, and self session management |
| **Google OAuth** | [`GoogleOAuth.md`](./GoogleOAuth.md) | Single sign-on for Berbagi Bites Jogja staff and Google identity linking |
| **Staff & Roles** | [`Staff.md`](./Staff.md) | Staff directory, role promotion/demotion matrix, division transfers, and kick/resign governance |
| **Users & Self-Profile** | [`Users.md`](./Users.md) | Universal user self-profile inspection, basic details modification (`name`, `phone_number`, `bio`, `address`), and unified avatar resolution |
| **Divisions** | [`Divisions.md`](./Divisions.md) | Organizational divisions reference lookup for staff filters, transfers, and war-slot configuration |
| **Heroes & Volunteers** | [`Heroes.md`](./Heroes.md) | Hero beneficiary registration, university email auto-enrollment, profile, and category assignments |
| **Beneficiary Categories**| [`BeneficiaryCategories.md`](./BeneficiaryCategories.md) | Management of beneficiary criteria, university domain associations, and public visibility |
| **Sponsors** | [`Sponsors.md`](./Sponsors.md) | Sponsor directory, tiers, and logo management |
| **Food Items** | [`FoodItems.md`](./FoodItems.md) | Food inventory, categories, expiration tracking, and stock management |
| **Donations** | [`Donations.md`](./Donations.md) | Food distribution events, quota allocation, hero claims, lifecycle transitions, and privacy masking |
| **Reimbursements** | [`Reimbursements.md`](./Reimbursements.md) | Operational expense claims, receipt file attachments, and payment approvals |
| **Donation Wars & Staff Shifts** | [`Wars.md`](./Wars.md) | Hero reservation war claims/cancellations, division shift slot CRUD, staff shift claims/cancellations, and staff self check-in |
| **Attendance & Bans** | [`AttendanceAndBans.md`](./AttendanceAndBans.md) | Hero and staff attendance tracking, unmarked filtering, automated/manual suspension governance, and coordinator pardons |
