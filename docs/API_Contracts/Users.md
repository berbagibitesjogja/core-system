# Users API Contract

Official API specification and request/response contracts for the Berbagi Bites Jogja User Self-Profile domain (`/api/v1/users`).

---

## 1. Overview & Architecture

The `/api/v1/users` domain provides self-service profile lookup and modification for **any authenticated account** (Super Admin, Core, Staff, and Hero volunteers).

### 1.1 Consolidated Avatar Representation (`profile_pic`)

To eliminate client-side fallback parsing and keep the API contract clean:
* `profile_pic` is exposed as a single nullable string (`*string`):
  * **Custom Upload**: If the user has an uploaded avatar in the system file store, `profile_pic` contains the storage UUID string (e.g., `"550e8400-e29b-41d4-a716-446655440000"`).
  * **Google OAuth Avatar**: If no custom upload exists but the user signed in via Google, `profile_pic` falls back to Google's public URL (e.g., `"https://lh3.googleusercontent.com/a/..."`).
  * **None**: If neither exists, `profile_pic` returns `null`.
* Frontends determine the asset origin easily: `profile_pic.startsWith("http") ? profile_pic : makeFileUrl(profile_pic)`.

---

## 2. Standard Envelopes

### 2.1 Success Response Envelope
```json
{
  "status": "success",
  "message": "User profile retrieved successfully",
  "data": { ... }
}
```

### 2.2 Error Response Envelope
```json
{
  "status": "error",
  "code": "ERROR_CODE_STRING",
  "message": "Safe human-readable summary of the error",
  "ref_id": "ref_a2a590df",
  "errors": {
    "field_name": "Specific actionable message for this field"
  }
}
```

---

## 3. Endpoints Overview

| Method | Endpoint | Auth | Role Guardrails | Description |
| :--- | :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/users/me` | Bearer JWT | Any authenticated user | Retrieve caller's personal profile and role affiliations |
| `PATCH` | `/api/v1/users/me` | Bearer JWT | Any authenticated user | Update caller's personal basic profile (`name`, `phone_number`, `bio`, `address`) |

---

## 4. Endpoints Specification

### 4.1 Get My Profile

Retrieves the caller's complete profile information, including their organizational role/division (if staff), Hero status, verified timestamp, and unified avatar.

* **Method:** `GET`
* **Path:** `/api/v1/users/me`
* **Authentication:** Bearer JWT (`TierAuthOnly`)

#### Request
No request parameters or body.

#### Responses

##### `200 OK` (Staff / Admin Caller)
```json
{
  "status": "success",
  "message": "User profile retrieved successfully",
  "data": {
    "id": "00000000-0000-0000-0000-000000000001",
    "email": "it@berbagibitesjogja.com",
    "name": "Tim IT",
    "phone_number": "620000000001",
    "bio": "Lead systems developer",
    "address": "Jl. Kaliurang KM 5, Sleman, DIY",
    "profile_pic": "https://lh3.googleusercontent.com/a/ACg8oc...",
    "is_active": true,
    "is_staff": true,
    "role": "super",
    "division_id": 1,
    "division_name": "IT",
    "is_hero": false,
    "email_verified_at": "2026-11-19T09:27:23+07:00",
    "created_at": "2026-11-19T09:27:23+07:00",
    "updated_at": "2026-11-19T11:51:52+07:00"
  }
}
```

##### `200 OK` (Hero Volunteer Caller)
```json
{
  "status": "success",
  "message": "User profile retrieved successfully",
  "data": {
    "id": "00000000-0000-0000-0000-000000000101",
    "email": "hero.ugm@mail.ugm.ac.id",
    "name": "Hero Mahasiswa UGM",
    "phone_number": "620000000101",
    "bio": null,
    "address": null,
    "profile_pic": null,
    "is_active": true,
    "is_staff": false,
    "is_hero": true,
    "email_verified_at": "2026-11-19T09:27:23+07:00",
    "created_at": "2026-11-19T09:27:23+07:00",
    "updated_at": "2026-11-19T09:27:23+07:00"
  }
}
```

##### `401 Unauthorized`
```json
{
  "status": "error",
  "code": "UNAUTHORIZED",
  "message": "Authentication required",
  "ref_id": "ref_91a0f81d"
}
```

---

### 4.2 Update My Profile

Mutates the caller's personal basic profile. Omitted fields remain completely untouched. Passing `null` or empty string `""` on nullable fields (`phone_number`, `bio`, `address`) clears the respective attribute.

* **Method:** `PATCH`
* **Path:** `/api/v1/users/me`
* **Authentication:** Bearer JWT (`TierAuthOnly`)

#### Request Body
```json
{
  "name": "Afif Volunteer",
  "phone_number": "6281234567890",
  "bio": "Passionate food rescuer",
  "address": "Jl. Kaliurang KM 5, Sleman, DIY"
}
```

| Field | Type | Required | Rules & Constraints |
| :--- | :--- | :--- | :--- |
| `name` | string | Optional* | 1 to 255 characters. Cannot be empty or whitespace-only (`VAL_001`). |
| `phone_number` | string or null | Optional* | Max 20 characters. Must be unique across active accounts (`VAL_002` if collision occurs). |
| `bio` | string or null | Optional* | Max 500 characters (`VAL_001` if > 500 characters). |
| `address` | string or null | Optional* | Free text string. |

*\*At least one field must be provided in the request payload.*

#### Responses

##### `200 OK`
```json
{
  "status": "success",
  "message": "User profile updated successfully",
  "data": {
    "id": "00000000-0000-0000-0000-000000000001",
    "email": "it@berbagibitesjogja.com",
    "name": "Afif Volunteer",
    "phone_number": "6281234567890",
    "bio": "Passionate food rescuer",
    "address": "Jl. Kaliurang KM 5, Sleman, DIY",
    "profile_pic": null,
    "is_active": true,
    "is_staff": true,
    "role": "super",
    "division_id": 1,
    "division_name": "IT",
    "is_hero": false,
    "email_verified_at": "2026-11-19T09:27:23+07:00",
    "created_at": "2026-11-19T09:27:23+07:00",
    "updated_at": "2026-11-19T12:14:34+07:00"
  }
}
```

##### `400 Bad Request` (Empty Name or Exceeded Limits - `VAL_001`)
```json
{
  "status": "error",
  "code": "VAL_001",
  "message": "Validation failed",
  "ref_id": "ref_ac713d7d",
  "errors": {
    "name": "Name cannot be empty",
    "bio": "Bio cannot exceed 500 characters"
  }
}
```

##### `400 Bad Request` (Duplicate Phone Number - `VAL_002`)
```json
{
  "status": "error",
  "code": "VAL_002",
  "message": "Validation failed",
  "ref_id": "ref_ed449993",
  "errors": {
    "phone_number": "Phone number is already registered"
  }
}
```

##### `401 Unauthorized`
```json
{
  "status": "error",
  "code": "UNAUTHORIZED",
  "message": "Authentication required",
  "ref_id": "ref_91a0f81d"
}
```
