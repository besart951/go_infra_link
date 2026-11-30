# Independent VM pilot

This Compose project hosts the built SvelteKit app, Go API, worker, PostgreSQL and Dex for two pilot users. Only the web gateway publishes a port, bound to host loopback. The API shares the gateway network namespace so it can verify the same loopback issuer that the browser sees. Each other service uses the project's own bridge. PostgreSQL and Dex use separate named volumes. The app creates a personal demo workspace on first login. Billing fixtures are available in the disposable local development stack.

## Install

On an amd64 build machine with Docker, Go, Vite+ and the frozen workspace dependencies, run `bash deploy/pilot/build-image.sh`. Load the resulting `infralink-pilot:<git-commit>` image on the VM using `docker save` and `docker load`. Copy `compose.yaml`, `init-db.sh` and `init-secrets.sh` into a dedicated root-owned deployment directory. Set `PILOT_IMAGE=infralink-pilot:<git-commit>` in its `.env`. Before first startup, check the available memory and disk, use `ss -lntH` to confirm port 19870 is free, and record the running containers, their start times and health. Confirm that the project name, volumes and directory belong exclusively to this pilot. From its directory run as root:

```sh
bash init-secrets.sh "$(sed -n 's/^PILOT_IMAGE=//p' .env)"
docker compose -p infralink-pilot up -d --wait --wait-timeout 150
curl --fail --silent --output /dev/null http://127.0.0.1:19870/health/ready
```

Use an SSH local forward from the workstation, replacing `VM` with its SSH alias:

```sh
ssh -o ExitOnForwardFailure=yes -N -L 127.0.0.1:19870:127.0.0.1:19870 VM
```

Open `http://127.0.0.1:19870` using this exact address for the OIDC redirect. The two accounts are `pilot@example.test` and `planung@example.test`. Their separately generated passwords are in `private/pilot.password` and `private/planung.password` on the VM. Invite the second account to the first project using an editing role. Open that invitation in a second browser profile to test simultaneous editing. Use separate browser profiles for any other development stack on loopback. After startup, compare the pre-existing containers, their start times and health with the preflight record.

## Operate

From the same directory use `docker compose -p infralink-pilot ps` for status and `docker compose -p infralink-pilot stop` to pause the pilot. For an update, stop the five pilot services before taking filesystem copies of both volumes and the private configuration. Keep the backups in restricted storage. Verify the copies in an isolated restore before replacing the old image and data. Load the new image, update the image reference and run the same Compose up command. Keep the previous image with its matching verified data backup for rollback. Application migrations run on API startup. Store pilot data on the VM's persistent disk. Automatic off-host backups and a public HTTPS origin require separate provisioning.
