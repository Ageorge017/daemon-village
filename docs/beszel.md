# Read from Beszel

[Beszel](https://beszel.dev) watches one or more machines. Daemon Village asks its hub
every 15 seconds and gives each machine a neighborhood. It is tested with Beszel 0.21.2.

## 1. Make a read-only user

1. In Beszel, add a user with the role `readonly`. Give it a password of its own.
2. Password sign-in must be on for this user, without a second factor.

Any role works, but Daemon Village only reads, so it needs no more than this one.

## 2. Share each system with that user

A read-only user sees nothing until somebody shares a system with it. That is done in
PocketBase, the database inside Beszel, with a superuser account:

1. Open `/_/` on your hub, such as `http://192.168.1.10:8090/_/`.
2. Open the collection **systems**, then the system.
3. Add the new user under **users**, and save.
4. Repeat this for every system. A system you add later must be shared too.

## 3. Connect

In an empty folder:

    curl -o compose.yaml https://raw.githubusercontent.com/Ageorge017/daemon-village/main/compose.example.yaml
    curl -o .env https://raw.githubusercontent.com/Ageorge017/daemon-village/main/.env.example

Fill in the address, e-mail and password in `.env`. Then see what that user can see, and start:

    docker compose run --rm daemon-village --adapter beszel --check
    docker compose up -d

The check lists every system, its containers and its extra disks. A system that is missing
here has not been shared yet.

To choose characters, put a [village.json](configuration.md#villagejson) in the same folder and
change the two marked places in `compose.yaml`. Without it, containers use their labels or become
generic villagers. The file must exist before the start, or Docker creates a folder in its place.

If the log says `no such host`, the container cannot look up your Beszel address. This is
common for names that exist only on your home network. Use the IP address in `.env`.
`localhost` will not work: inside a container it means the container itself.

## 4. Watch a disk or NAS

Beszel's agent can watch more than the system disk. For an agent in Docker, mount a folder
of that disk or share below `/extra-filesystems`. The part after two underscores is its name:

    volumes:
      - /mnt/nas/.beszel:/extra-filesystems/nas__NAS:ro

Recreate the agent, run the check again and look for `Extra disks`. Then
[build a warehouse for it](landmarks.md). Use the name exactly as the check prints it.

## Good to know

- Beszel refreshes once a minute, so changes take up to about 75 seconds to appear.
- With `CONTAINER_DETAILS=false` on the hub, stopped containers, memory limits, exit codes
  and labels stay unknown.
- A system you pause in Beszel is covered in fog, but raises no alarm.
