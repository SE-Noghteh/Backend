# Backend

Job seeker signup follows the existing clean architecture structure:

- `internal/domain/entities`: job seeker, pending signup OTP, and login attempt records.
- `internal/domain/enums`: separate city, interest, and gender types, allowed values, and membership validation.
- `internal/domain/valueobjects`: Jalali dates, access tokens, and authenticated principals.
- `internal/domain/errors`: framework-independent signup and authentication errors.
- `internal/domain/ports`: separate account, OTP, login attempt, and token revocation repository contracts, plus SMS, password hashing, and token interfaces.
- `internal/application`: signup validation, OTP verification, login, and authentication through a unit of work.
- `internal/infrastructure/persistence/models`: GORM models and table definitions, separate from queries.
- `internal/infrastructure/persistence/repositories/postgres`: focused repositories and explicit domain/model mapping. Other infrastructure packages implement Ferzz SMS, bcrypt, and JWT.
- `internal/presentation`: HTTP request/response schemas, Swagger examples, Gin controllers, shared error mapping, and Bearer authentication middleware. Controllers map transport requests into plain application inputs. Wire connects implementations to interfaces.

Copy `.env.example` to `.env` when setting up a new environment, then configure PostgreSQL, `SMS_TOKEN`, and a random `JWT_SECRET` of at least 32 bytes. JWT configuration defaults to issuer `zedlancer`, audience `zedlancer-api`, and a one-hour access token lifetime (`JWT_ACCESS_TOKEN_TTL=1h`, configurable from `1m` to `24h`). The application refuses to start with an invalid JWT configuration. The local `.env` is ignored by Git. Run:

```sh
go run ./cmd/migrate
go run ./cmd/app
```

Migration creates `job_seekers`, `job_seeker_signup_otps`, `job_seeker_login_attempts`, and `revoked_access_tokens`. Startup also runs GORM AutoMigrate. Phone and national code have unique database indexes. Jalali birth dates are stored as `YYYY/MM/DD` text; they are validated against Jalali month lengths and leap years before persistence. Interests use a PostgreSQL JSONB array. Pending registrations are stored in JSONB alongside their OTP challenge and contain only the password hash.

By default, the API accepts CORS requests from any origin with browser credentials disabled. To restrict CORS to your frontends and enable browser credentials for those origins, set `CORS_ALLOWED_ORIGINS` to a comma-separated list of exact origins, such as `http://localhost:3000,https://app.example.com`. The same setting applies to Docker Compose.

API flow:

1. `GET /v1/job-seekers/signup-options` returns the Persian city names, ten interests, and allowed genders (`female`, `male`). Use `GET /v1/provinces` for all 31 provinces and `GET /v1/cities?province=...` to list cities for the selected province. Send the exact names returned by the location endpoints.
2. `POST /v1/job-seekers/signup` accepts one `multipart/form-data` submission with the whole profile, password, and required `identity_document` and `verification_video`. Use `GET /v1/provinces` and `GET /v1/cities?province=...` for matching `province` and `city`, and send `postal_code` as a 10-digit string. Use `birth_year`, `birth_month`, and `birth_day` for the Jalali birth date, and repeat `interests` for each selected interest. JSON signup bodies are no longer accepted. The first page of the birth certificate must be a PNG or JPEG up to 5 MiB. The video must be MP4/MOV/WebM, 1-20 seconds, up to 50 MiB. The complete request is limited to 56 MiB. Configure S3 and ffprobe before signup. After validation and private upload, the API stores a pending registration and sends a six-digit OTP using `https://gateway.ferzz.ir/send`, returning HTTP 202. No account exists until verification succeeds. `+989...` and `989...` mobile numbers are normalized.

```sh
curl -X POST http://localhost:8081/v1/job-seekers/signup \
  -F 'first_name=Test' -F 'last_name=User' \
  -F 'national_code=0013547895' \
  -F 'province=تهران' -F 'city=تهران' -F 'address=Your address' \
  -F 'postal_code=0123456789' \
  -F 'birth_year=1388' -F 'birth_month=1' -F 'birth_day=1' \
  -F 'gender=male' -F 'interests=INTEREST_FROM_SIGNUP_OPTIONS' \
  -F 'phone=09123456789' -F 'password=choose-a-private-password' \
  -F 'identity_document=@birth-certificate.png' -F 'verification_video=@verification.mp4'
```

3. `POST /v1/job-seekers/verify-otp` with `{"phone":"09123456789","otp":"123456"}` checks the received code. Successful verification atomically creates the account and consumes the challenge, returning HTTP 201 and public identity fields. Replace `123456` with the code actually received. Verification cannot change the stored profile or password.
4. `POST /v1/job-seekers/login` with `{"phone":"09123456789","password":"choose-a-private-password"}` returns HTTP 200 with `access_token`, `token_type: "Bearer"`, `expires_at`, and the public account identity. Only verified accounts can login.
5. `GET /v1/job-seekers/me` with header `Authorization: Bearer <access_token>` returns the authenticated account identity.
6. `POST /v1/job-seekers/logout` with the same header returns HTTP 204 and revokes that token. Repeating logout with the same unexpired token also returns 204. Other sessions remain active. Reusing a revoked token on a protected endpoint returns 401.
7. `GET /v1/job-seekers/documents/video` with the same authorization returns a private download link for the authenticated job seeker's video, valid for five minutes and returned with `Cache-Control: no-store`.

Job seeker documents use random private keys under `job-seekers/` in the existing S3 bucket. Include that prefix in your bucket credentials' PutObject/GetObject/DeleteObject permissions. PostgreSQL stores the document metadata in the `identity_document` and `verification_video` JSONB columns. Pending signup also stores both references, and OTP resend reuses both files. The new columns are nullable for older accounts. Previously submitted, unexpired pending registrations can still verify under the existing OTP rules. Failed submissions clean up new uploads. Replacing a pending signup or deleting an account cleans up its files after commit. Admins can obtain a five-minute download link for the birth certificate from `GET /v1/admin/job-seekers/{id}/documents/identity`.

The shared location catalog uses the [end-of-1404 Iranian administrative divisions workbook](https://github.com/sajaddp/list-of-cities-in-Iran/blob/ace21bb251f96ced350bbc01541acffd71121feb/offical/list.xlsx). It contains 31 provinces and 1,458 province–city choices. Names come from province (`Coderec=1`) and city (`Coderec=5`) rows, with Persian ی and ک normalized. Numbered subdivisions are omitted when a single corresponding city exists in the same county. The API retains names shared by multiple provinces in each province's list.

Use the applicant's own national code, which must pass the Iranian checksum. Passwords must be 8–72 bytes and are stored with bcrypt. All displayed profile fields are required, with at least one distinct interest. Birth dates must be real Jalali dates. Job seekers must be between 15 and 22 years old inclusive, based on their full birth date. Signup returns HTTP 400 before uploading files or sending an OTP when the applicant is outside this range, with `{"statusCode":400,"message":"اطلاعات ثبت‌نام معتبر نیست.","data":null}`.

OTP codes expire after five minutes and permit five failed verification attempts, including malformed codes. Pending registration expires after 30 minutes. To resend a code, `POST /v1/job-seekers/otp` with `{"phone":"09123456789"}`. Resend requires a pending validated registration and a 60-second wait. A new challenge replaces the old challenge. If the pending registration expires, submit signup again. Only salted OTP hashes are persisted. Phone-scoped PostgreSQL transaction locks serialize signup, resend, verification, and login requests.

Login returns the same generic error for unknown accounts and incorrect passwords, and uses a dummy bcrypt comparison for unknown phone numbers. Five failed attempts per normalized phone within a 15-minute window block further login attempts until that window ends. Failed attempts are committed to PostgreSQL; successful login clears them. JWTs use HS256 and include the subject, job seeker role, issuer, audience, issued-at, not-before, expiration, and a random token ID. Verification checks signature, algorithm, issuer, audience, time claims, role, and identity; authentication also checks that the account still exists and is verified. Logout persists token IDs and their expiration in PostgreSQL so revocation survives application restarts and applies to all instances. JWTs are never stored in the revocation table. Expired revocation rows can be removed after their `expires_at` time. There is no refresh endpoint; login again after expiry.

API messages are in Persian regardless of the request language. Responses with localized messages include `Content-Language: fa`. Error responses contain `statusCode`, `data`, and either a Persian `message` or a `messages` object keyed by request field. Common error statuses are 400 for invalid input or missing pending registration, 401 for invalid OTP/credentials/access token, 409 for an existing phone or national code, 429 for resend cooldown or login throttling, and 503 for SMS delivery failure. Login token responses and `/me` use `Cache-Control: no-store`.

Run checks with `go test ./...` and `go vet ./...`. Unit tests use an in-memory repository and fake SMS sender; they send no real messages.

All account types share the SMS sender. For OTPs other than password-reset codes, when the provider accepts a send, the application logs `OTP sent` with the destination and plaintext `code`, including resends. View these entries with `docker compose logs -f api`. Failed sends do not log the code; PostgreSQL still stores only salted OTP hashes.

An opt-in PostgreSQL integration test verifies the full signup â†’ verification â†’ login â†’ JWT authentication flow using a fake SMS sender and rolls back all test fixtures. Run from PowerShell: `$env:RUN_POSTGRES_INTEGRATION='1'; go test ./internal/infrastructure/persistence -run TestPostgresSignupVerificationAndLogin -count=1 -v`. It uses the database in `.env` and runs schema migrations.

To test in Swagger UI, start the server with `go run ./cmd/app` and open <http://localhost:8081/swagger/index.html> (use your `APP_PORT` if different). The UI and its assets are served by the application; no external Swagger account or CDN is needed.

Swagger groups APIs in this order: Job seekers, Parents, Individual employers, Legal employers. Endpoints within each group follow the signup, verification, login and account-management workflow.

Expand each endpoint and click **Try it out**, then **Execute**:

1. Fetch `/job-seekers/signup-options` to see allowed values.
2. Submit `/job-seekers/signup` with your details, phone, and password. This automatically sends a real SMS.
3. Submit `/job-seekers/verify-otp` with the same phone and received code. The code is never returned by the API.
4. Submit `/job-seekers/login` with the same phone and password. Swagger automatically attaches the returned token to subsequent protected requests.
5. Execute `/job-seekers/me`. Manual **Authorize** also accepts either the bare token or `Bearer <access_token>`.
6. Execute `/job-seekers/logout` to revoke the token. Swagger then clears its authorization. Swagger saves authorization in browser local storage and restores it after refresh or reopening the browser until the original JWT expires (one hour by default). Refreshing never extends expiration. Logout and a 401 from a protected endpoint clear saved authorization; expired or malformed tokens are removed before restoration.

Swagger sends requests to the current server and port automatically. The specification is available at `/swagger/doc.json`, with generated JSON/YAML files in `docs/`. After changing endpoint annotations or request/response schemas, regenerate with `go generate ./cmd/app` and restart the server.

Swagger authentication interceptor tests use Node built-in testing: `node --test internal/presentation/swagger/initializer.test.cjs`. The PostgreSQL integration test also checks HTTP login, authenticated requests, logout, replay rejection, and session isolation.

## Account deletion

Call `DELETE /v1/{role}/me` with the account bearer token and `{"password":"current-password"}`. Supported roles are `job-seekers`, `parents`, `individual-employers`, and `legal-employers`.

A successful request returns `200` and invalidates the account's access tokens. Deleting a parent disconnects linked job seekers. Deleting an employer removes its postings and attachments and keeps financial receipts. A positive employer wallet balance returns `409`.

## Signup review and corrections

The API supports job seekers, parents, individual employers and legal employers. Replace `{role}` with `job-seekers`, `parents`, `individual-employers`, or `legal-employers`.

| Endpoint | Access and response |
|---|---|
| `GET /v1/{role}/signup/status` | Send the `tracking_code` from `verify-otp` in `X-Signup-Tracking-Code`, or send the account bearer token. Returns `pending`, `needs_correction`, `approved`, or `rejected`, plus submission dates, field issues and correction counts. Existing accounts can get their tracking code from this endpoint using their bearer token. |
| `GET /v1/{role}/signup` | Requires the account bearer token. Returns current form data and temporary URLs for uploaded documents. |
| `PUT /v1/{role}/signup` | Requires the account bearer token and `needs_correction` status. Submit multipart form data with the current `correction_attempts`, the same multipart field names as the role’s original signup, and any replacement files. Returns the updated status. |

For example, send `correction_attempts=0` and `last_name=Ahmadi` as multipart fields. Send all three birth date parts together to change a birth date. Repeat `interests` or `activities` for each selection. Existing clients can also send a JSON patch in `data`. Use each field in one place. Omitted fields and documents retain their values. A request must change at least one value or replace a file to consume a correction. Clear optional text with an empty multipart value, or clear optional fields and documents with JSON `null` in `data`. If sent, `phone` must match the verified number. The parent invitation field `code` is accepted for form compatibility. Account authorization uses the bearer token, and `consent_accepted`, when sent, must be true. Password changes require a new login.

With an admin bearer token, `GET /v1/admin/signup-correction-fields` returns the editable signup fields and English and Persian labels for all four account types. Use the `field` value in `field_issues` when `reviewable` is true. The password can be changed through the correction form and has `reviewable: false`.

The admin review routes accept `field_issues` with a field name and message for each rejected field. Send the `correction_attempts` from the admin detail response when reviewing an updated submission. For example:

```json
{"status":"rejected","correction_attempts":0,"field_issues":[{"field":"identity_document","message":"تصویر واضح‌تری بارگذاری کنید."}]}
```

Job seekers can read `correction_history` in the existing signup form and status responses. Admins can read the same history on the job seeker's detail and review responses. Entries appear oldest first and include the correction count, review time, reviewer message, and field-specific feedback. Current `field_issues` still describe the changes requested on the current submission. A resubmission clears the current issues and keeps the history.

The original submission uses zero correction opportunities. A successful PUT consumes one opportunity and returns the signup to `pending`. The fifth corrected submission can still be approved. If the admin rejects it, the account is deleted and the old tracking code continues to show `rejected` and the final field issues. The final job seeker admin review response includes `status: "rejected"` and the correction history. An employer account with a positive wallet balance returns HTTP 409 on final rejection and stays pending. In Swagger, authorize with the account token for reading or changing the form. For status tracking, the **SignupTrackingCode** authorization accepts the code returned by OTP verification and takes precedence over the token. A new signup receives a new tracking code and starts with five opportunities. A parent starts a new signup with a fresh invitation from a job seeker.

## Job seeker parent approval

After signup OTP verification, `signup_status` remains `pending` until the required approvals are complete. Parent connection alone controls the parent-approval flow: `parent_connected` is derived from the stored `parent_id`, with no internal stage or completion marker. Once a parent is connected, both parent approval APIs reject further requests with HTTP 409 and `{"message":"parent already connected"}`. Ages 15-17 must connect a parent; ages 18-22 can leave it disconnected. Verified job seekers can log in while pending.
1. For an already registered parent, call `POST /v1/job-seekers/parent-approval/registered` with `{"phone":"09129876543"}`. This creates a seven-day request with `connection_status: "pending"`. The signed-in parent must approve it before the connection takes effect. Check the result through `GET /v1/job-seekers/parent-approval/request`. For a new parent, call `POST /v1/job-seekers/parent-approval/invite` with `first_name`, `last_name`, and `phone`. This attempts to text a seven-day invitation code. The authenticated `GET /v1/job-seekers/parent-approval/request` returns `invitation_code` and `expires_at` for newly issued, active invitations. Invitations saved before this change can still be used with their original code. The invite response includes `invitation_sms_sent` and the code for manual sharing if delivery fails. Wait 60 seconds before issuing another invitation to the same phone. An existing verified parent can approve requests from multiple children.
2. The parent first calls `POST /v1/parents/invitations/validate` with `{"code":"RETURNED_INVITATION_CODE"}`. It returns the saved first/last name, phone, child's first name and expiry. Invalid, replaced, expired or consumed codes return HTTP 400. Code validation does not consume it; the same code is required for signup. OTP verification uses the saved phone number and OTP instead.
3. Submit `POST /v1/parents/signup` as multipart form data: `code`, `relationship` (`father`, `mother`, or `guardian`), `password` (8-72 bytes), `consent_accepted=true`, `identity_document` (PNG/JPEG, up to 5 MiB) and `consent_video` (MP4/MOV/WebM, 1-20 seconds, up to 50 MiB). The complete request is limited to 56 MiB. Name and phone come only from the invitation and cannot be changed through this form. The documents are private. The API returns HTTP 202 after sending an OTP to the saved parent's phone. No parent account exists yet.
4. Call `POST /v1/parents/verify-otp` with `{"phone":"09129876543","otp":"123456"}`, using the OTP actually received by SMS. The invitation saved with the pending signup is checked internally for validity. It atomically creates the parent, links the job seeker, consumes the invitation and pending signup, and completes the child's parent-connection step. Returns HTTP 201 with public parent identity. Passwords and document keys are not returned.

Parent OTPs expire after five minutes and allow five failed attempts, including malformed codes. Resend using `POST /v1/parents/otp` with `{"code":"RETURNED_INVITATION_CODE"}` after 60 seconds. Pending parent signup lasts 30 minutes, without extending the seven-day invitation expiry. A valid saved invitation is required for every parent signup/OTP operation; parents cannot self-register by phone. Only invitation hashes and salted OTP hashes are stored. Parent passwords are bcrypt hashes. Failed submissions clean up newly uploaded documents, replacements clean up old pending documents after commit, and verification reuses the saved documents. Include the `parents/*` prefix in S3 PutObject/GetObject/DeleteObject permissions. Existing parents do not resubmit documents or repeat signup when another child links them.

### Parent account APIs

| Endpoint | Purpose |
| --- | --- |
| `POST /v1/parents/login` | Sign in with phone and password and obtain a parent JWT. A phone-verified parent can sign in while admin review is pending. |
| `GET /v1/parents/me` | Read the signed-in parent's own profile and current admin review status. |
| `GET /v1/parents/children` | List connected children with their signup status. |
| `GET /v1/parents/connection-requests` | List the signed-in parent's pending requests. |
| `POST /v1/parents/connection-requests/{job_seeker_id}/decision` | Submit `{"approved":true}` or `{"approved":false}`. Only an approval connects the child. |
| `POST /v1/parents/logout` | Revoke the current parent JWT. |
| `POST /v1/parents/forgot-password` | Request a password reset code. |
| `POST /v1/parents/verify-reset-otp` | Verify the code and receive a one-time reset token. |
| `POST /v1/parents/reset-password` | Submit the reset token and new password. A successful reset invalidates all previous parent JWTs. |

Parent JWTs use a distinct role. Login permits five failed attempts per normalized phone in a 15-minute window. Password reset OTPs are isolated from signup OTPs, expire after five minutes, and allow five failed attempts. Startup migrations preserve existing parent connections and add storage for new connection requests, login attempts and reset challenges. Deleting a job seeker clears that user's invitation and connection request while preserving the shared parent account and other children.

## Password reset

Use the same three public JSON endpoints under one of these prefixes: `/v1/job-seekers`, `/v1/parents`, `/v1/individual-employers`, or `/v1/legal-employers`.

1. `POST /forgot-password` with `{"phone":"09123456789"}` requests a six-digit OTP. The response is HTTP 202 for unknown numbers and for repeats inside the 60-second cooldown. No new SMS is sent in either case.
2. `POST /verify-reset-otp` with `{"phone":"09123456789","otp":"123456"}` consumes the OTP and returns HTTP 200 with `reset_token` and `expires_in: 300`. The code expires after five minutes and permits five failed attempts.
3. `POST /reset-password` with `{"reset_token":"RETURNED_TOKEN","new_password":"NewPassword123!"}` sets the password, consumes the token and invalidates existing sessions. The token expires after five minutes and works only for the account type that issued it. Job seeker and parent passwords must be 8–72 bytes. Employer passwords must be 12–72 bytes and include uppercase, lowercase, a digit and a symbol.

Reset OTPs are independent of signup and phone-change codes. Only hashes of reset codes and tokens are stored, and reset codes are kept out of SMS logs. A new OTP request after the cooldown replaces any prior reset challenge or token for that phone and account type. Codes issued before the two-step flow was deployed must be requested again. A job seeker phone change or account deletion invalidates that account's outstanding reset challenge.

## Job seeker phone changes and account deletion

All three endpoints require `Authorization: Bearer <access_token>` from a job seeker login and accept JSON.

| Method and endpoint | JSON body | Success |
| --- | --- | --- |
| `POST /v1/job-seekers/phone-change` | `{"new_phone":"09129876543"}` | 202: OTP sent to the new number |
| `POST /v1/job-seekers/phone-change/verify` | `{"new_phone":"09129876543","otp":"123456"}` | 200: updated account identity |
| `DELETE /v1/job-seekers/me` | `{"password":"your-current-password"}` | 200: `{"message":"Account deleted successfully"}` |

The current phone stays active until the new number is verified. Phone numbers are normalized just as during signup. The new number must differ from the current one and must not belong to another job seeker; availability is checked again during verification. Login uses the new number after success; existing JWT sessions stay valid because they identify the account by ID.

Repeat the phone-change request to resend after 60 seconds. Only the latest destination/code is valid. Each account has its own phone-change challenge, separate from signup: codes expire after five minutes and permit five failed verification attempts. Failed attempts persist, successful verification consumes the code, and changing the destination does not bypass the resend cooldown. Never use the signup OTP endpoints to confirm a phone change.

Deletion requires the current account password. Five failed password confirmations share the existing login throttle (five failures within 15 minutes). Deletion atomically removes the account, its phone-change challenge, and its login-attempt record. Existing access tokens immediately fail subsequent authentication. Its verification video is removed after the database commit; storage cleanup failures are logged for operational follow-up. Deletion is permanent. Startup/migration automatically adds `job_seeker_phone_change_otps` without changing existing profiles.

## Run everything with Docker

Docker Compose runs the Go API, PostgreSQL, and RustFS together. It waits for storage to be healthy, creates the private bucket automatically, and then starts the API. Database migrations run when the API starts. The API image includes `ffprobe` for video validation.

Keep your existing `.env`. For a new installation, copy `.env.docker.example` to `.env` and replace the database password, JWT secret, SMS token, and storage credentials. The JWT secret must be at least 32 bytes. Do not overwrite an existing `.env` containing your credentials.

If the standalone storage service is running, stop it first without deleting its files:

```sh
docker compose -f compose.storage.yaml down
```

Start the complete stack:

```sh
docker compose up -d --build --wait
docker compose ps
```

For local use, open Swagger at <http://127.0.0.1:8081/swagger/index.html> and the storage console at <http://127.0.0.1:9001>. On the VPN server, use <http://192.168.6.217:8081/swagger/index.html> and <http://192.168.6.217:9001>. Set `API_HOST_PORT=8082` in `.env` if port 8081 is already used. The API talks to `db:5432` and `s3:9000` on the Docker network.

PostgreSQL uses a separate persistent `zedlancer_postgres_data` volume; existing host database records are not imported automatically. RustFS reuses `zedlancer-storage_s3_data`, including files from the standalone setup. Use one storage setup at a time. PostgreSQL is accessible only inside the Docker network; the API and storage ports bind to localhost.

```sh
docker compose logs -f api
docker compose down
```

`down` stops the stack and retains data. To permanently delete this stack's database and uploaded files, use `docker compose down --volumes`. Rebuild with `docker compose up -d --build --wait` after code changes. This Compose setup uses local S3 storage; remote provider settings are used when running the backend directly instead.

## Admin login and account approval

Job seeker responses now expose three approval flags: `parent_connected`, `admin_approved` (the job seeker's own admin review), and `admin_approved_parent` (the linked parent's current admin review). Overall `signup_status` is `pending` or `approved`. For ages 15-17, all three flags must be true to be approved. For ages 18-22, only `admin_approved` must be true: a parent connection or parent review is not required. The old `is_approved` field is replaced by these explicit flags and status.

There is no stage tracking in the API, domain, or database. Clients use `parent_connected` for the parent flow, plus `signup_status` and the admin approval flags for acceptance. Admins can review a minor after the parent has connected, in either review order, but overall acceptance waits for both the parent and the child to be admin approved. Adults can be reviewed after signup OTP verification without using parent approval APIs. A shared parent's approval or rejection immediately changes overall acceptance for every linked minor on the next read; it does not overwrite the children's own admin review decisions. Adults are unaffected by their optional parent's review.

Pending/rejected job seekers may still log in and see their status. Detailed `admin_approval_status` (`pending`, `approved`, `rejected`), `admin_review_message`, and `admin_reviewed_at` remain available alongside the new acceptance fields. Parent signup verification returns its initial admin review status.

The `admins` table contains exactly `username` and `password`; `password` stores a bcrypt hash. There is no admin signup or OTP API. Startup creates the table. Run this SQL to add an admin:

```sql
CREATE EXTENSION IF NOT EXISTS pgcrypto;
INSERT INTO admins (username, password)
VALUES ('admin', crypt('REPLACE_WITH_A_STRONG_PASSWORD', gen_salt('bf', 10)));
```

Admin login accepts any nonempty password up to 72 bytes that matches the stored bcrypt hash. Admin usernames are case-sensitive and limited to 100 bytes. `POST /v1/admin/login` accepts `{"username":"admin","password":"YOUR_PASSWORD"}` and returns an expiring admin JWT. Send it as `Authorization: Bearer <access_token>` on every other admin endpoint. Swagger authorizes automatically after login. User tokens cannot access admin APIs, and admin tokens cannot access user APIs. Five failed login attempts per username within 15 minutes trigger the same temporary lockout policy as user login; attempts are stored separately in `admin_login_attempts`. Removing an admin row invalidates their tokens on subsequent requests.

| Method and endpoint | Purpose |
| --- | --- |
| `GET /v1/admin/job-seekers` | List minors with connected parents and adults; defaults to pending overall acceptance |
| `GET /v1/admin/job-seekers/{id}` | View full job seeker profile and review status |
| `GET /v1/admin/job-seekers/{id}/documents/video` | Get a private five-minute verification-video download URL |
| `POST /v1/admin/job-seekers/{id}/review` | Review a minor with a connected parent, or a verified adult |
| `GET /v1/admin/parents` | List parents; defaults to pending |
| `GET /v1/admin/parents/{id}` | View parent identity and review status |
| `GET /v1/admin/parents/{id}/documents/{kind}` | Get a private five-minute download URL; kind is `identity` or `consent-video` |
| `POST /v1/admin/parents/{id}/review` | Review a parent; their decision also controls linked minors' acceptance |

Job seeker lists accept `status=pending|approved|rejected|all`; `pending` excludes job seekers whose own admin review is rejected; approved minors awaiting parent approval remain pending. `rejected` selects the job seeker's own admin rejection. Parent lists accept `status=pending|approved|rejected|all`; pending excludes rejected parents. Both lists default to `pending`. Use `rejected` or `all` to retrieve rejected accounts. Both accept `limit` (default 20, maximum 100), and nonnegative `offset`. Results include `data` and `total`, ordered oldest first. Review requests require `{"status":"approved"}` or `{"status":"rejected","message":"Please submit a clearer video"}`. A message is optional, with a maximum of 1000 characters; a rejection without one gets a default message. Review responses return the updated account and a success message. A corrected version must be pending when it is reviewed. Decisions store the reviewer username and UTC timestamp. Missing accounts return 404; reviewing a minor before a parent is connected returns 409. Passwords and private storage keys are never included in admin responses.

Swagger keeps the existing four sections in order and adds **Admin** at the end, with login followed by each account's list, profile, documents and review operation. Migrations add review fields to job seekers and parents; existing accounts default to `pending` without losing their profiles.

### Employer admin APIs

Use an admin JWT with these endpoints. Use the ID from the employer list for either profile type.

| Endpoint | Purpose |
| --- | --- |
| `GET /v1/admin/employers` | List verified employers with `type=individual\|legal\|all` and `status=pending_review\|approved\|rejected\|all`. Defaults to pending review across both types. Supports `limit` (1–100, default 20) and `offset` (default 0). |
| `GET /v1/admin/employers/{id}` | Get the applicable `individual` or `legal` profile and its `available_documents`. |
| `GET /v1/admin/employers/{id}/documents/{kind}` | Get a private five-minute link for a document listed on the profile. |
| `POST /v1/admin/employers/{id}/review` | Submit `{"status":"approved"}` to approve or `{"status":"rejected","message":"Please submit a clearer document"}` to reject. The message is optional. |

A review records the decision, message, reviewer, and time. Employer `/me` returns the current `review_status`, decision message, and review time. Approved employers can manage job postings. Phone-verified employers can still sign in and check their status while pending or rejected.

## Work agreements and collaboration

Approving a work application through `PUT /v1/employer/applications/{id}/decision` reserves the applicant and returns a `contract_id`. Use that ID in each role's work agreement URLs. Dates use Gregorian `YYYY-MM-DD` and Tehran calendar days. Amounts use whole toman.

Agreement and collaboration lists return `id`, `title`, and `status`, with optional `status`, `limit`, and `offset` filters. Details and successful actions include an `actions` array with the HTTP method and path available to the signed-in role. Use the latest plan's `revision` when reviewing or approving it, and as `base_revision` when submitting a revision.

### Create and review a work posting

Save the completed work form with `POST /v1/employer/job-postings/drafts`. Use the returned `id` with `GET /v1/employer/job-postings/{id}` for step 5. The frontend displays the saved information and handles the confirmation checkbox. For step 6, use the existing publication quote and wallet APIs, then call `POST /v1/employer/job-postings/{id}/publish` to charge the publication fee and publish that draft. A retry returns the saved receipt.

| Input | Required information |
| --- | --- |
| Posting | `title`, `description`, and `details`. |
| Details | `category`, `expected_output`, `apply_deadline`, `start_date`, `delivery_deadline`, and `budget_toman`. |
| Optional details | `skills`, `delivery_format`, `minimum_age`, `maximum_age`, and `versions`. The age bounds default to 14 and 100. |
| Each explicit version | `title`, `description` for the expected output, `acceptance_criteria`, `delivery_date`, and `payment_percent`. Dates must be in order and within the project dates. Shares must total 100. |
| Optional attachments | In a multipart request, put the posting JSON in `posting` and repeat the `attachments` field for each file. |

For `details.skills`, fetch `GET /v1/skills` and send up to 30 distinct names exactly as returned, for example `["طراحی پست و استوری", "طراحی رابط کاربری"]`. Drafts and edits report unknown names using a field path such as `details.skills[0]`.

Omit `versions` for a single final delivery. The agreement uses the posting's expected output and final deadline, with a 100% share.

When draft or edit validation fails, HTTP `400` includes a `messages` object with Persian messages keyed by JSON field path, such as `details.start_date` or `details.versions[0].delivery_date`. Version indices in error paths start at 0.

Selecting a job seeker for a posting with `expected_output` opens the agreement at `awaiting_work_delivery_plan_review`. The agreement includes the price, dates, expected output, and saved version plan. The job seeker can approve the full revision or send `{"revision":1,"decision":"approve","version":1}` to approve one version. Individual approvals appear in `delivery_plan.approved_versions`. A request for changes uses the existing per-version comments.

Edit a posted plan with `PUT /v1/employer/job-postings/{id}` while the selected job seeker is still reviewing it or has requested changes. A changed posting creates a new agreement revision and clears partial approvals. After the job seeker approves every version, the posting is locked and the agreement moves to final approval. Older postings follow the terms and delivery-plan endpoints below.

### Work agreement APIs

`GET /v1/employer/work-agreements` and `GET /v1/job-seekers/work-agreements` list agreements that have yet to enter collaboration. Append `/{id}` for details.

| Actor | Method and path | Request or result |
| --- | --- | --- |
| Employer | `PUT /v1/employer/work-agreements/{id}/terms` | For older postings, send `amount_toman`, `start_date`, `delivery_deadline`, and optional `requires_parent_approval`. Minors always require a linked parent's approval. |
| Employer | `PUT /v1/employer/work-agreements/{id}/terms/cancellation` | Withdraw before the job seeker approves the terms. |
| Job seeker | `PUT /v1/job-seekers/work-agreements/{id}/terms/approval` | Approve the submitted terms. |
| Employer | `PUT /v1/employer/work-agreements/{id}/delivery-plan` | For older postings, send `base_revision` and ordered `versions`, each with `title`, `description`, `delivery_date` and whole-number `payment_percent`. Dates must fit the agreed term window and shares must total 100. Use base revision 0 for the first plan. |
| Job seeker | `PUT /v1/job-seekers/work-agreements/{id}/delivery-plan/review` | Send `revision` and `decision` of `approve` or `request_changes`. Changes require `comments` with one `{version, comment}` per version being returned. Version numbers start at 1. |
| Both parties | `PUT /v1/{role}/work-agreements/{id}/final-approval` | Use `employer` or `job-seekers` as `{role}`. Each party sends the approved plan `revision` and `accepted: true`. The frontend supplies the standard agreement clauses. |
| Linked parent | `PUT /v1/parents/work-agreements/{id}/parent-decision` | When required, send `revision` and `decision` of `approve` or `reject`. |

Once all required approvals are in, the employer and job seeker can read `collaboration_path` on their agreement detail. Follow that path using the same contract ID. Approved agreement details remain available at the agreement URL.

### Work collaboration APIs

`GET /v1/employer/work-collaborations` and `GET /v1/job-seekers/work-collaborations` list work that has entered collaboration, including work awaiting funding. Append `/{id}` for the current version, deliveries, payout progress, and available actions.

The paths below are relative to the appropriate `/v1/{role}/work-collaborations/{id}` base. Use `employer`, `job-seekers`, or `admin` for `{role}`.

| Actor | Method and path | Request or result |
| --- | --- | --- |
| Job seeker | `PUT /versions/{version}/submissions/{attempt}` | Upload multipart evidence in one or more `attachments` fields. The `submit_version` action path supplies the version and attempt. |
| Employer, job seeker, admin | `GET /versions/{version}/submissions/{attempt}/attachments/{attachmentId}` | Call the attachment's `download_path` to get a five-minute download URL. |
| Employer | `PUT /versions/{version}/submissions/{attempt}/review` | Send `decision` of `approve` or `request_correction`. Corrections require a `comment` and open another attempt. Approval records the version's share for release. |
| Employer or job seeker | `POST /ratings` | After completion, send a `score` from 1 to 5 and an optional `comment`. |
| Employer, job seeker, admin | `GET /ratings` | Read the recorded scores and comments. |

An attachment's `id` is assigned by the backend and starts at 1 for each submission attempt. It identifies the file within that attempt. The latest submission for each version includes `attachments` with `id`, `name`, and `download_path`. Call that path with the same bearer token to receive the temporary download URL.

After all required approvals, the backend attempts to reserve the entire price from the employer wallet and closes the posting when that succeeds. If the balance is short, the employer sees `funding.wallet_balance_toman` and `funding.shortfall_toman` in the collaboration detail. Use the [Employer finance flow](#finance-and-wallets) for any shortfall. In `per_version` mode, each approval releases the version share and unlocks the next version. With `release_mode: end`, approvals record each share and the last approval releases the full amount. Amounts are deposited into the job seeker's wallet. Evidence uses the existing private storage policy of up to five PDF, PNG, or JPEG files of up to 10 MiB each under `contracts/*`.

Startup moves eligible unfunded legacy work negotiations back to the terms stage for fresh approvals. It retains the old records. Existing work that already has an outstanding checkout, delivery or case history, or a previous funding or settlement record remains available as historical contract detail. Review open legacy agreements and reconcile any external payments before retiring the legacy operational process. The former change-request, receipt, dispute, settlement and checkout mutations accept internship agreements only.

### Work agreement chat

Chat opens as soon as the employer approves the application and receives a `contract_id`. The employer and selected job seeker can exchange messages throughout negotiation and delivery. A cancelled, rejected, or completed agreement closes live chat and keeps message history available to both participants.

Read the role-specific work agreement or collaboration detail and use its `chat.history_path` and `chat.websocket_path`. Both link to the same conversation. The socket path is included while the agreement is open.

| Actor | History | WebSocket |
| --- | --- | --- |
| Employer | `GET /v1/employer/work-agreements/{id}/chat/messages` | `/v1/employer/work-agreements/{id}/chat/ws` |
| Job seeker | `GET /v1/job-seekers/work-agreements/{id}/chat/messages` | `/v1/job-seekers/work-agreements/{id}/chat/ws` |

History uses the actor's bearer token. It returns the latest 50 messages in chronological order by default. Use `before_id` set to the returned `next_before_id` for the preceding page, with `limit` from 1 to 100. `can_send` indicates whether the agreement still accepts messages.

Connect with a WebSocket client. Use `wss://` when the API is served over HTTPS. Within five seconds, send an authentication frame with the raw access token for that role. Keep the token out of the URL.

```json
{"type":"auth","token":"<access_token>","after_id":42}
```

Set `after_id` to the last message actually displayed, or omit it to replay from the beginning. After the server sends `{"type":"ready"}`, send a message like this.

```json
{"type":"send","client_id":"dc0aa30f-b7af-4433-8049-dbbbafaeeb24","text":"Can we discuss the delivery plan?"}
```

Messages contain up to 2,000 characters. Use a unique `client_id` for each message and reuse it with the same text on retry. The server acknowledges the sender with `{"type":"sent","client_id":"…","id":43}` and delivers `{"type":"message","message":{…}}` to both participants. Render the `message` event and deduplicate by its ID. Message objects contain `id`, `sender`, `client_id`, `text`, and `created_at`. An event with `type: "error"` and `code: "chat_closed"` means the collaboration ended. The history endpoint remains available.

## Support tickets

Job seekers and employers can open tickets. Use the same bearer token used for the rest of the account. The ticket creator and support admins can read the thread and download its files. Each operation appears under **Ticket** in Swagger.

1. Call `GET /v1/tickets/categories`. Only `collaboration` and `internship` return `requires_reference: true`.
2. For those categories, call `GET /v1/tickets/options/{category}`. It returns agreements from every stage, including completed agreements. Employers also see their own postings, including drafts. Send the selected item's `kind` and `id` as `reference_kind` and `reference_id`. Omit both for the other categories.
3. Call `POST /v1/tickets` with `category` and `message`. Use multipart form data to include files, repeating `attachments` for up to five PDF, PNG, or JPEG files of up to 10 MiB each. With text alone, the API also accepts JSON.
4. Use `GET /v1/tickets` for your list and `GET /v1/tickets/{id}` for the ticket and its messages. To read older history, send `before_id` set to the last response's `next_before_id`. Send more messages with `POST /v1/tickets/{id}/messages`; the owner can post several before the admin replies.
5. Admins use `GET /v1/admin/tickets` to see tickets across accounts. They read and reply through the same thread URLs and use `PUT /v1/admin/tickets/{id}/status` with `{"status":"closed"}` or `{"status":"open"}` to close or reopen a ticket.

New tickets and messages from the creator set the status to `open`. Admin replies set it to `answered`. A `closed` ticket accepts new messages after an admin reopens it. List endpoints support `status`, `category`, `limit`, and `offset`.

Use `GET /v1/tickets/{id}/messages/{messageId}/attachments/{attachmentId}` to obtain a five-minute download URL. Private ticket files use the S3 prefix `tickets/*`. Grant the backend PutObject, GetObject, and DeleteObject on that prefix.

## Internship agreements and stipend payments

For an internship, create checkout with `POST /v1/employer/contracts/{id}/payments` and an `Idempotency-Key`. A terminally failed attempt can be retried with a new key. Late or mismatched verified payments are marked `requires_reconciliation`. A verified initial payment closes the posting atomically. Unpaid and end-paid internships close after the last required approval. Current internship payment modes are `unpaid`, `end`, and `per_stage`. Paid internships use the payment gateway and callback. Historical contracts retain their original payment modes. Check `GET /v1/contracts/{id}/payment-schedule` for amounts, installment IDs, and funding and payout status.

Use `POST /v1/admin/contracts/{id}/settlement` with `destination: wallet` to credit an approved stipend or refund to the finance wallet. Use a unique settlement reference. Historical integrations may omit `destination` or send `external` to record a transfer made outside the platform with its bank reference. The gateway adapter processes incoming payments.

For local tests, set `WORK_PAYMENT_SIMULATION=true` with both gateway credentials empty. On an agreement awaiting employer payment, the same checkout endpoint returns `status: simulated` and schedules the internship without contacting a gateway. No actual payment or held amount is recorded. Retrying for the same agreement returns the existing simulation. Use this mode only with test data.

The payment adapter requires `WORK_PAYMENT_GATEWAY_URL` (an HTTPS service base URL) and `WORK_PAYMENT_GATEWAY_TOKEN` (the private bearer token for that service). Its contract is:

- `POST /payments` takes `payment_id`, `amount_toman` and RFC3339 `expires_at`, creates checkout idempotently by `payment_id`, and returns an HTTPS `payment_url`. Charge the given whole-toman amount and use the platform's merchant account.
- `GET /payments/{payment_id}` returns authoritative `status` as `pending`, `failed` (terminal), or `paid`. For paid attempts it also returns the unique `reference`, the verified whole-toman `amount_toman`, and the RFC3339 `paid_at`. The amount and reference must come from the provider's verified transaction.
- The adapter reports changes by posting `{"payment_id":"…"}` to `/v1/payments/callback/gateway` and retries delivery on transient errors. The backend verifies each callback with the adapter before updating its records. Use the checkout expiry sent by the API. Any positive payment arriving after the cutoff requires reconciliation.

### Employer dashboard postings

`GET /v1/employer/postings` lists the signed-in individual or legal employer’s own work and internship postings, newest first, in all statuses. Send the employer bearer token. You can filter with `opportunity_type=work` or `opportunity_type=internship` and paginate with `limit` (default 20, maximum 100) and `offset`. The response includes `data`, `total`, `limit`, and `offset`.

## Finance and wallets

Swagger groups these routes under **Employer finance**, **Job seeker finance**, and **Admin finance**. Amounts are integer toman. The employer prefix is `/v1/employer/finance` and the job seeker prefix is `/v1/job-seekers/finance`. Send the matching role's bearer token.

| Available to | Method and path relative to the role prefix | Purpose |
| --- | --- | --- |
| Both | `GET /summary` | Available balance, escrow, and role-specific financial totals |
| Both | `GET /transactions`, `GET /transactions/{id}` | Filtered history and a single transaction with its timeline |
| Both | `GET /transactions/{id}/report` | Print-ready HTML for printing or saving as PDF |
| Both | `GET /contracts/{id}` | Contract statement with funding, escrow, approved shares and settlement |
| Both | `GET /destinations`, `POST /destinations` | List or save masked bank cards and Iranian Sheba numbers |
| Both | `PUT /destinations/{id}/default`, `DELETE /destinations/{id}` | Set a default or remove a destination |
| Both | `GET /withdrawals`, `POST /withdrawals` | List requests or reserve spendable balance for a withdrawal |
| Both | `GET /withdrawals/{id}`, `POST /withdrawals/{id}/cancel` | Read a request or cancel it before processing |
| Employer | `POST /top-ups`, `GET /top-ups/{id}`, `POST /top-ups/{id}/verify` | Open checkout, read payment status, or refresh it from the gateway |
| Employer | `POST /contracts/{id}/fund` | Reserve the fully approved work contract amount from the wallet |
| Employer | `GET /invoices`, `GET /invoices/{id}/print` | List and print publication and escrow invoices |

1. For an employer top-up, send an `Idempotency-Key` and one of `{"purpose":"wallet","amount_toman":500000}`, `{"purpose":"publication"}`, or `{"purpose":"contract","contract_id":42}`. The server calculates publication and work contract shortfalls from current balances. Open the returned `payment_url` and poll the stored status or call `/verify`. The shared callback at `POST /v1/payments/callback/gateway` independently verifies the attempt before crediting funds. It also handles direct internship funding.
2. After a publication top-up is paid, retry the same draft's publish action or retry the internship posting with the same publication key. For work escrow, call `POST /contracts/{id}/fund` after approval. An `unfunded` response includes the shortfall. A verified contract top-up attempts to reserve the full agreed amount. If the wallet still falls short, the verified top-up remains in the wallet.
3. Save a destination using `number`, `holder_name`, optional `bank_name` and `is_default`. The server retains only the last four digits. A new destination starts as `pending`. After external identity and bank verification, an admin records the result and an opaque `verification_reference` at `PUT /v1/admin/finance/destinations/{id}/review`.
4. Request withdrawal using `{"amount_toman":100000,"destination_id":42}` with an `Idempotency-Key`. The request reserves the money immediately. The admin decision endpoint at `PUT /v1/admin/finance/withdrawals/{id}/decision` records processing and the external outcome. Confirmed failure, rejection, cancellation, or reversal restores the reserve once. A paid or reversed withdrawal needs its external bank reference.
5. Admins can read the wallet audit events at `GET /v1/admin/finance/ledger`, review checkout amounts at `GET /v1/admin/finance/top-ups`, and reconcile a flagged checkout at `PUT /v1/admin/finance/top-ups/{id}/reconciliation`. For paid work with a missed deadline and no submission awaiting review, `POST /v1/admin/finance/contracts/{id}/partial-settlement` records a reason, credits approved shares not already released, and returns the remaining escrow to the employer.

History supports `type`, `status`, `contract_id`, `from`, `to`, `limit`, and `offset`. Pass UTC dates as `YYYY-MM-DD`. The employer's `type=wallet` includes top-ups and withdrawals. Job seekers can use `type=deposits`, `type=withdrawals`, or `type=in_progress`. Reports require the owner's token. Production top-ups use the configured payment gateway. Withdrawal requests and audit trails are persisted, with identity verification and bank payouts performed externally.

### Pay and publish an internship posting

An approved, phone-verified employer submits the complete posting with their bearer token in one request. Use `POST /v1/employer/internship-postings` for internships. For work, follow [Create and review a work posting](#create-and-review-a-work-posting). The server deducts the fixed fee of 150,000 toman, creates the published posting, and records the receipt in one transaction. HTTP `201` returns `id`, `status: published`, `published_at`, `fee_toman`, and `balance_after_toman`. Insufficient funds return `402` without creating a posting. An expired application deadline returns `409`.

The optional `GET /v1/employer/posting-publication` returns the fee and wallet balance for either posting type. The fee is separate from the work budget or internship stipend. Send a new `Idempotency-Key` of up to 128 printable ASCII characters without spaces for each intended posting. A retry with the same key and posting data returns the original receipt. Reusing the key with different data returns `409`.

Dates use Gregorian `YYYY-MM-DD`. Monetary amounts use whole toman. The route sets `details.opportunity_type`. If supplied, it must match the route.

- See [Create and review a work posting](#create-and-review-a-work-posting) for the required and optional work posting fields.
- Internship postings require `details.internship` with learning outcomes, responsibilities, and scheduling fields. The description defaults to the responsibilities. Use `payment_mode: end` or `per_stage` with a positive `total_stipend_toman` for paid internships. Use `unpaid` for unpaid internships.
- To save a work draft with attachments, send its JSON in the `posting` text field of a `multipart/form-data` request. Repeat the `attachments` file field for up to five PDF, PNG, or JPEG files of up to 10 MiB each. The initial files are included in the published posting.
- Use `GET`, `PUT`, or `DELETE` on `/{id}` in either group to manage an owned posting. For work postings, `PUT /v1/employer/job-postings/{id}/attachments` replaces the attachment set. An empty multipart form clears the set. The review response includes five-minute download links. Grant the backend PutObject, GetObject, and DeleteObject on the private S3 `job-postings/*` prefix.

PostgreSQL stores balances in `employer_wallets` and receipts in `job_posting_publications`. A wallet without funding has a zero balance. Wallet top-ups require a trusted funding workflow.

### Search opportunities

`GET /v1/opportunities` returns public work and internship postings whose status is `published` and whose application deadline is today or later in Iran. Search with `q` for a literal substring of the title. Persian and Arabic forms of ی and ک are equivalent, and a half-space matches a space.

`GET /v1/opportunities/{id}` returns the public detail for a published posting. It includes the description, employer display name and approval status, skills, work or internship terms, and five-minute signed attachment links. Work postings can specify `details.deliverables` and `details.delivery_formats`. Expired or filled postings remain readable with `accepting_applications=false` and status `expired` or `closed`. The response includes `published_at` when a publication timestamp was recorded. The public route returns 404 for unpublished postings.

- Sort with `newest` (default), `closest_deadline`, or `highest_amount`. Amount means the project budget for work or the monthly stipend for internships. Unpaid internships count as zero toman.
- Repeat `category`, `work_mode`, `age_group`, `opportunity_type`, `skill_level`, `duration`, or `city` to match any selected value within that filter. Different filters are combined. The city comes from the employer profile. The age groups `under_18` and `18_to_23` match overlapping posting age ranges, and the under-18 group also requires parental approval.
- Amount bounds `min_amount_toman` and `max_amount_toman` are inclusive. For duration, use `under_3_days`, `up_to_week`, `up_to_month`, or `over_month` for 1–2, 3–7, 8–30, or more than 30 days respectively. Work uses `duration_days` if provided, otherwise the difference between the delivery and application deadlines, with one day when both deadlines match. Internship duration uses 30 days per month.
- Use `limit` and `offset` to paginate. The response includes `total` for all matching postings before pagination. Posting data without a skill level remains searchable and appears when no skill level filter is selected.

### Job seeker opportunity dashboard

`GET /v1/skills` returns the full public catalog of 100 Persian skill names as a `skills` array of strings.

`GET /v1/job-seekers/opportunities` requires a job seeker JWT. The dashboard accepts one `tab` per request. Use `all` (default), `for_me`, `work`, `internship`, or `saved`. It uses the public title search, amount filters, pagination, and sorting options. The tab replaces the `opportunity_type` filter.

- `for_me` includes postings with at least one required skill in the job seeker's profile. It sorts by `best_match` by default. The integer `match_percent` in the dashboard response is the percentage of distinct posting skills present in the profile. If the job seeker has no skills saved, this tab returns an empty list.
- Read or replace profile skills with `GET` or `PUT /v1/job-seekers/me/skills`. Send `{"skills":["طراحی پست","فتوشاپ"]}` to replace the list or an empty array to clear it.
- Use `PUT` or `DELETE /v1/job-seekers/opportunities/{id}/saved` to save or remove an opportunity for the authenticated job seeker. The dashboard includes the `saved` flag for each result.

## Individual employers

The employer account is split into `employers` (shared `id` and `type`), `individual_employers` (one profile per employer ID), and `legal_employers` (the legal entity and its authorized representative). Both employer types have their own signup and authentication endpoints. Each employer type has its own pending signup table. Employer logins share phone-based throttling and transaction locks; job seeker challenges and lockouts remain separate.

The frontend owns its step navigation. The backend receives **one multipart signup submission** containing the complete individual profile, account credentials, and files. It validates and stores that submission, then sends an OTP automatically. A separate verification request checks the phone and code and creates the account. It does not save frontend profile stages.

| Endpoint | Purpose |
| --- | --- |
| `GET /v1/individual-employers/signup-options` | Existing cities/genders plus provinces and their cities |
| `POST /v1/individual-employers/otp` | Resend OTP only for an existing pending signup |
| `POST /v1/individual-employers/signup` | Receive complete multipart information and send OTP automatically; returns 202 |
| `POST /v1/individual-employers/verify-otp` | Verify phone/code and create the employer account; returns 201 |
| `POST /v1/individual-employers/login` | Phone/password login; returns an employer JWT |
| `GET /v1/individual-employers/me` | Authenticated employer identity and review status |
| `POST /v1/individual-employers/logout` | Revoke the current employer token |
| `GET /v1/individual-employers/documents/{kind}` | Private signed download for your own `identity`, `business-license`, or `video` |

In Swagger, expand signup, click **Try it out**, complete its form fields, choose the required files, and submit. Signup has no OTP field: successful submission sends the first SMS automatically. Then call `/individual-employers/verify-otp` with `{"phone":"09123456789","otp":"123456"}` using the actual received code. Do not upload files again. Login is rejected until verification succeeds. Login uses the existing JSON phone/password request format. Swagger automatically attaches and remembers the resulting JWT until its expiry. Swagger has one active authorization at a time; login with the account type whose endpoints you are testing.

Required profile fields: first/last/father name, valid national code, gender, Jalali `birth_year`/`birth_month`/`birth_day`, matching province/city, residence address, ten-digit postal code, phone, and password. Business name, business activity, website/social-page URL, email, and `has_legal_guardian` are optional. Passwords require 12â€“72 bytes including uppercase, lowercase, a number, and a symbol. The business license (`Ø¬ÙˆØ§Ø² Ú©Ø³Ø¨`) is optional and is saved as SQL NULL when absent.

`identity_document` is required: PDF, PNG, or JPEG, up to 5 MiB. Optional `business_license` uses the same limits. `verification_video` is required: MP4, MOV, or WebM, 1â€“20 seconds, up to 50 MiB. Uploaded content is inspected on the server; filenames and client Content-Type headers are not sufficient. Install `ffprobe` on PATH or set `FFPROBE_PATH` to its executable. ffmpeg is only needed to generate integration-test video fixtures.

All document bytes and the video are stored behind the `ports.Storage` interface using the S3 adapter. PostgreSQL stores the profile and object references/content types/sizes, not the binary files. Keys use random identifiers and do not contain names, phone numbers, or national codes. S3 uploads use no public-read ACL. Download URLs require authentication, are scoped to the requesting employer, expire after five minutes, and are returned with `Cache-Control: no-store`. Successful registration starts with `review_status=pending_review`; admins can review the employer with the API below. Phone-verified employers may login while review is pending.

### Local S3 storage

The local setup uses [RustFS](https://docs.rustfs.com/en/installation/container), with persistent Docker storage and ports bound to this computer. Set these values in the ignored `.env`, using your own random access key and secret:

```dotenv
S3_BUCKET=zedlancer-local
AWS_REGION=us-east-1
S3_ENDPOINT=http://localhost:9000
S3_DOCKER_ENDPOINT=http://host.docker.internal:9000
S3_PUBLIC_ENDPOINT=http://localhost:9000
S3_USE_PATH_STYLE=true
AWS_ACCESS_KEY_ID=your-local-access-key
AWS_SECRET_ACCESS_KEY=your-random-local-secret
```

Start Docker Desktop, then run from the repository root:

```sh
docker compose -f compose.storage.yaml up -d --wait
go run ./cmd/storage-init
```

The initializer creates the private bucket and can be rerun. The S3 endpoint is <http://localhost:9000>; open the console at <http://localhost:9001> and log in with `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY` from `.env`. Run the backend with `go run ./cmd/app`. For the complete Docker stack, follow the Docker instructions above instead; it starts storage and initializes the bucket automatically. `S3_PUBLIC_ENDPOINT` keeps signed browser downloads accessible. Restart a running backend after changing `.env`.

Verify real uploads, private access, signed downloads, and deletion from PowerShell:

```powershell
$env:RUN_LOCAL_S3_INTEGRATION='1'
go test ./internal/infrastructure/storage -run TestLocalS3Integration -count=1 -v
Remove-Item Env:RUN_LOCAL_S3_INTEGRATION
```

Stop storage with `docker compose -f compose.storage.yaml down`. Its named volume retains uploaded files; adding `--volumes` deletes them.

For a remote S3 provider, configure its existing private bucket and credentials instead:

```dotenv
S3_BUCKET=your-private-bucket
AWS_REGION=your-bucket-region
S3_ENDPOINT=
S3_PUBLIC_ENDPOINT=
S3_USE_PATH_STYLE=false
FFPROBE_PATH=ffprobe
```

For a remote provider, unset `S3_DOCKER_ENDPOINT` (or set it to the remote endpoint) and leave `S3_PUBLIC_ENDPOINT` empty to sign downloads using the normal S3 endpoint.

The AWS SDK uses its standard credential chain: IAM role, AWS profile, or `AWS_ACCESS_KEY_ID` / `AWS_SECRET_ACCESS_KEY` (plus `AWS_SESSION_TOKEN` for temporary credentials). No credentials are embedded in code or Swagger. For S3-compatible services, set their endpoint and enable path-style addressing if required. Allow `s3:PutObject`, `s3:GetObject`, and `s3:DeleteObject` on `arn:aws:s3:::your-private-bucket/individual-employers/*`. The bucket must already exist and its policy must keep objects private. Missing bucket configuration leaves other APIs available and returns 503 for employer uploads; it never falls back to public or local disk storage.

Pending information is stored in JSONB with a password hash and private file references; no employer account exists yet. OTPs expire after five minutes, allow five failed attempts, and have a 60-second resend cooldown. The pending submission is valid for 30 minutes. Resend requires an existing pending submission and does not re-upload files. After pending expiry, submit the information again. Verification, parent/profile creation, and OTP consumption run atomically within the unit of work. Failed attempts are committed. Verification uses the stored information and cannot change profile fields or the password. Partially uploaded objects are deleted on failed submission; replacing a pending submission removes its old objects only after the replacement succeeds. Cleanup errors are logged for operational follow-up. No raw OTP or password is persisted. The shared JWT implementation validates the account role, so an employer token cannot authenticate as a job seeker even if numeric IDs coincide.

`go test ./...` covers employer validation, nullable license handling, OTP expiry/lockout, password login, JWT role isolation, logout, upload cleanup, actual ffprobe inspection, and the S3 HTTP protocol against a local test server. For the real PostgreSQL multipart flow, run `$env:RUN_POSTGRES_INTEGRATION='1'; go test ./internal/infrastructure/persistence -count=1 -v` in PowerShell. These tests use fake SMS/storage and roll back database fixtures; they send no real messages or live S3 uploads.

## Legal employers

The legal employer flow uses the same clean architecture boundaries and shared OTP, password, JWT, media validation, and S3 interfaces as individual employers. GORM migrates `legal_employers` with a one-to-one `employers` foreign key, unique phone/company national identifier, and `legal_employer_signup_otps` for pending submissions.

| Endpoint | Purpose |
| --- | --- |
| `GET /v1/legal-employers/signup-options` | Legal entity types, representative positions, provinces/cities, genders, and the existing ten activities |
| `POST /v1/legal-employers/signup` | Submit the complete multipart form and automatically send OTP; returns 202 |
| `POST /v1/legal-employers/verify-otp` | JSON phone/otp; atomically create the legal profile and consume pending signup; returns 201 |
| `POST /v1/legal-employers/otp` | Resend OTP for a pending submission, after 60 seconds |
| `POST /v1/legal-employers/login` | JSON phone/password; returns a `legal_employer` JWT |
| `GET /v1/legal-employers/me` | Authenticated company, representative, contact information and review status |
| `POST /v1/legal-employers/logout` | Revoke the current token |
| `GET /v1/legal-employers/documents/{kind}` | Owner-only signed download for `establishment`, `identity`, `activity-license`, `authorization`, or `video` |

Required form fields match the organization and representative screenshots: company name, legal entity type, eleven-digit company national ID, numeric registration number, twelve-digit economic code, matching province/city, office address/postal code, representative first/last name, position, gender, valid personal national code, activities, phone, and password. `has_tax_file` is a boolean; email and website are optional. Select one to ten distinct values from the existing activities list. Send each activity under the repeated multipart key `activities` (Swagger supports this array). Company identifier format is validated locally; official organization and representative authority checks remain a document review process.

Required files are `establishment_document` (establishment notice or official gazette), `identity_document` (representative identity), and `verification_video`. Documents accept PDF/PNG/JPEG up to 5 MiB each; video accepts MP4/MOV/WebM, 1-20 seconds, up to 50 MiB. Set `requires_activity_license=true` and upload `activity_license` when the activity requires licensing. Representative position `attorney` requires `authorization_document` (power of attorney). Optional documents persist as SQL NULL when absent. The signup request is limited to 76 MiB. Terms acceptance, password confirmation, and frontend step navigation remain frontend responsibilities.

In Swagger, fetch signup-options, submit the legal signup form and files once, verify the received code using verify-otp, then login. Codes last five minutes, permit five failed attempts, and pending submissions last 30 minutes. Login issues the configured one-hour token by default. Swagger automatically authorizes and preserves it across refresh; logout revokes it. Legal, individual employer, and job seeker roles cannot access one another's protected routes. Phone verification permits login while `review_status` is `pending_review`; document approval is separate.

Legal uploads use private S3 keys under `legal-employers/`; allow the same PutObject/GetObject/DeleteObject permissions on that prefix as for `individual-employers/`. Existing S3 credentials and ffprobe configuration are reused. Failed submissions clean up new objects, while failed replacements preserve the old submission and its files. Verification uses stored information and never re-uploads files. Unit tests and the opt-in PostgreSQL integration flow use fake SMS/storage, real bcrypt/JWT and ffprobe, and roll back database fixtures.

Admin parent list, detail, and review responses include `child_ids`, an array of connected job seeker IDs (for example, `"child_ids": [12, 34]`). Parents with no connected children return `"child_ids": []`.
