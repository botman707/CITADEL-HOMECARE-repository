# AWS EC2 deployment with Docker Compose

This guide deploys the complete stack on one EC2 instance: Caddy, the Nginx website, the Go API, the Python analytics service, and PostgreSQL. Caddy obtains and renews the website's HTTPS certificate. PostgreSQL runs in Compose as requested; its data must be on persistent encrypted EBS storage and backed up off-instance.

This is a single-server setup, not a highly available architecture. You are responsible for operating the EC2 host and PostgreSQL, testing restores, patching, monitoring, and scaling.

## 1. Prepare AWS

1. Create an EC2 instance running a supported 64-bit Linux distribution. Choose capacity for the web app, Go API, Python service, and PostgreSQL workload.
2. Allocate an Elastic IP and point the site's DNS `A` record (for example, in Route 53) to it. Caddy needs the domain to resolve to this instance before it can obtain a certificate.
3. Configure the instance security group to allow inbound TCP 80 and 443. Do not expose ports 8000, 5432, 5433, 8080, or 8081. Restrict SSH to an administrator IP or use AWS Systems Manager Session Manager; do not allow SSH from the whole internet.
4. Use encrypted EBS volumes. For PostgreSQL, attach a persistent encrypted EBS volume and mount it at `/srv/citadel-data` on boot. Create `/srv/citadel-data/postgres` for the database bind mount. Verify the device before formatting or mounting it; follow AWS's EBS instructions for the chosen Linux distribution. Configure the required system mount before Docker starts (do not mark it `nofail`), and verify it with `mountpoint -q /srv/citadel-data`.
5. Attach an EC2 instance profile with only the permissions needed for administration and encrypted backups to a private S3 bucket. Do not install long-lived AWS access keys on the instance.
6. Install Docker Engine and the Docker Compose v2 plugin using the official instructions for the chosen Linux distribution. Keep the Compose project under `/opt/citadel`.

Copy the application source to `/opt/citadel` using your private source-control or secure file-transfer method. Do not copy `.env` files, database data, or credentials from a development machine.

## 2. Create the production environment file

From the project directory, create a private environment file:

```sh
cp .env.aws.example .env.aws
chmod 600 .env.aws
```

Edit `.env.aws` and replace every placeholder:

- `PUBLIC_DOMAIN`: the DNS name pointed at the instance's Elastic IP.
- `POSTGRES_PASSWORD`: a new random hexadecimal password. Hex avoids URL-escaping problems in the PostgreSQL connection string.
- `POSTGRES_DATA_VOLUME`: `/srv/citadel-data/postgres`.
- `AUTH_ENCRYPTION_KEY`: base64-encoded 32 random bytes; this encrypts administrator TOTP secrets at rest.
- `INTAKE_PROXY_TOKEN`: a separate random value of at least 32 characters, shared by the website proxy and Go API only.
- `INTERNAL_ANALYTICS_TOKEN`: another independent random value for Go-to-Python analytics requests.

For example, generate independent values on a trusted machine with `openssl rand -hex 32` for the hexadecimal secrets and `openssl rand -base64 32` for `AUTH_ENCRYPTION_KEY`. Store them in an approved password manager. Do not commit `.env.aws`, put secrets in frontend build arguments, or paste them into chat or logs. Keep the encryption key backed up securely; losing it makes stored TOTP secrets unreadable.

## 3. Validate and start the stack

Run these commands from `/opt/citadel`, after DNS points to the Elastic IP and the EBS mount is ready:

```sh
docker compose --env-file .env.aws -f compose.yaml -f compose.aws.yaml config --quiet
docker compose --env-file .env.aws -f compose.yaml -f compose.aws.yaml up -d --build
docker compose --env-file .env.aws -f compose.yaml -f compose.aws.yaml ps
```

The production overlay builds the frontend with TOTP administrator authentication and disables local analytics. It also requires the production intake and analytics secrets. The API and frontend containers fail to start if the intake-proxy token is absent or too short.

Caddy exposes ports 80 and 443 and automatically obtains HTTPS certificates for `PUBLIC_DOMAIN`. The website, API, Python service, and PostgreSQL use the private Compose network; the other host port bindings are loopback-only. The database migration is applied by the Go API on startup.

Check the public HTTPS endpoint:

```sh
curl --fail https://YOUR_DOMAIN/api/healthz
```

## 4. Bootstrap administrator access

Create the first administrator once:

```sh
docker compose --env-file .env.aws -f compose.yaml -f compose.aws.yaml exec go-api go-api admin create-user --email you@example.com --role admin
```

The command prints a temporary password. Store it securely, sign in at `https://YOUR_DOMAIN/portal`, enroll a TOTP authenticator, and save the recovery codes. Create staff accounts individually and deactivate accounts promptly when access is no longer needed. Do not reuse the development `ADMIN_DEV_TOKEN`.

## 5. Backups and operations

- Configure automated encrypted EBS snapshots and regular PostgreSQL logical backups to a private, versioned S3 bucket. Test restoring backups to a separate environment before relying on them.
- An example one-off logical backup, using the instance profile for S3 access:

  ```sh
  docker compose --env-file .env.aws -f compose.yaml -f compose.aws.yaml exec -T postgres pg_dump -U citadel_app -d citadel -Fc | aws s3 cp - "s3://YOUR_PRIVATE_BUCKET/citadel/$(date -u +%Y%m%dT%H%M%SZ).dump" --sse aws:kms
  ```

- Monitor disk space, memory, container health, certificate renewal, failed submissions, and database availability. Rotate the proxy token in both services together.
- Before updating, take a database backup, update the source, then rebuild with `docker compose ... up -d --build`. Do not use `docker compose down -v`; it can remove database volumes.
- Keep the instance and container images patched. Do not expose the Docker daemon or PostgreSQL to the internet.

The form contains care-related fields that may be sensitive personal data. Before accepting real enquiries, confirm the applicable lawful basis, privacy notice, retention/deletion, staff access, incident response, and healthcare obligations. Do not ask users to include detailed medical information in free text. Pending requests are not confirmed appointments.
