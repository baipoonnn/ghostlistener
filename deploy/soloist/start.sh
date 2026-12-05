# Runs Soloist with a silent PulseAudio sink.
#
# Soloist is not in the image, because Spotify doesn't allow redistributing it.
# This script downloads it from Spotify's CDN into /data/bin on first start and
# checks for a newer build once a day. Each build stops working 89 days after
# Spotify made it, so a newer build replaces the running one: Soloist is stopped,
# the container exits, and the restart policy starts it on the new build.
#
# The API key comes from SOLOIST_API_KEY and is stored in /data on every start,
# so a new key in compose.yaml applies after a restart. `setup-key` stores one
# typed in by hand instead. Either way it goes in on stdin, never on the command
# line, where other processes could read it.
set -e

BIN=/data/bin/soloist
TGZ=/data/bin/soloist.tgz

fail() {
	printf 'soloist startup error: %s\n' "$1" >&2
	exit 1
}

arch=$(uname -m)
case "$arch" in
	x86_64) URL=https://soloist-builds.spotifycdn.com/soloist_release_x86_64.tar.gz ;;
	aarch64|arm64) URL=https://soloist-builds.spotifycdn.com/soloist_release_arm64.tar.gz ;;
	*) fail "Unsupported architecture $arch. This image supports Linux x86_64 (amd64) and aarch64 (arm64)." ;;
esac

if ! mkdir -p /data/bin 2>/dev/null || [ ! -w /data/bin ]; then
	fail "Cannot write to /data. The soloist container runs as UID 1000 (sol). Make the mounted folder writable by UID 1000 (chown -R 1000:1000 <folder>), use a named volume, or in rootless Podman set UserNS=keep-id:uid=1000,gid=1000 and add :Z if SELinux is enabled."
fi

# fetch installs Spotify's latest build. It fails when there is nothing newer.
fetch() {
	mkdir -p /data/bin
	if [ -f "$TGZ" ]; then
		code=$(curl -sS -L -R -z "$TGZ" -o "$TGZ.new" -w '%{http_code}' "$URL") || return 1
	else
		code=$(curl -sS -L -R -o "$TGZ.new" -w '%{http_code}' "$URL") || return 1
	fi
	if [ "$code" != 200 ] || cmp -s "$TGZ.new" "$TGZ"; then
		rm -f "$TGZ.new"
		return 1
	fi
	tmp=$(mktemp -d)
	if tar -xzf "$TGZ.new" -C "$tmp" && install -m 755 "$tmp/soloist" "$BIN.new" && mv "$BIN.new" "$BIN"; then
		mv "$TGZ.new" "$TGZ"
		rm -rf "$tmp"
		echo "start.sh: installed the latest Soloist build from Spotify's CDN"
		return 0
	fi
	rm -rf "$tmp" "$TGZ.new"
	return 1
}

# A failed download is fine as long as an older build is there.
fetch || [ -x "$BIN" ] || fail "Could not download Soloist from $URL and no cached copy exists in /data/bin. Check that this container has internet access and DNS, and that soloist-builds.spotifycdn.com is reachable."

if [ "$1" = setup-key ]; then
	exec "$BIN" setup-api-key --data-dir /data
fi

if [ "$SOLOIST_API_KEY" = "your-soloist-api-key" ]; then
	fail "SOLOIST_API_KEY is still the example placeholder. Create a Soloist API key in your app at developer.spotify.com and put it in your compose file or environment."
fi
if [ -n "$SOLOIST_API_KEY" ]; then
	printf '%s\n' "$SOLOIST_API_KEY" | "$BIN" setup-api-key --data-dir /data >/dev/null || fail "Could not save SOLOIST_API_KEY into /data/credentials/api_key. Check that /data is writable and that SOLOIST_API_KEY is valid."
	unset SOLOIST_API_KEY
fi
if [ ! -f /data/credentials/api_key ]; then
	fail "No Soloist API key is configured. Create one in your app at developer.spotify.com, then set SOLOIST_API_KEY in your Docker or Podman config (or run this image once with setup-key)."
fi

# A restarted container keeps the old PulseAudio pid file, so clear it first.
rm -rf /tmp/pulse-* "$HOME"/.config/pulse/*-runtime
pulseaudio --daemonize=yes --exit-idle-time=-1 --disallow-exit || fail "PulseAudio failed to start inside the soloist container. Check the container logs and permissions for /tmp and \$HOME."
sleep 1
pactl load-module module-null-sink sink_name=nullsink >/dev/null || fail "Could not create PulseAudio's silent audio sink. Check that PulseAudio started cleanly."
pactl set-default-sink nullsink || fail "Could not select PulseAudio's silent audio sink."

"$BIN" --device-name "${SOLOIST_DEVICE_NAME:-ghostlistener}" --ws 127.0.0.1:3679 --data-dir /data "$@" &
pid=$!
trap 'kill -TERM "$pid" 2>/dev/null' TERM INT

# Once a day, look for a newer build and restart onto it.
(
	while sleep 86400; do
		if fetch; then
			kill -TERM "$pid"
			break
		fi
	done
) &

wait "$pid" || true
wait "$pid" 2>/dev/null || true
